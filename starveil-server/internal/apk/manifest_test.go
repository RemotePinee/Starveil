package apk

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func buildTestAXML(pkg, name string, code int) []byte {
	stringsList := []string{"versionCode", "versionName", "package", "manifest", pkg, name}
	poolChunk := encodeUTF8StringPool(stringsList)

	// resMap 只含前两项：versionCode(0x0101021b)、versionName(0x0101021c)
	resMap := make([]byte, 8+8)
	binary.LittleEndian.PutUint16(resMap[0:2], chunkResMap)
	binary.LittleEndian.PutUint16(resMap[2:4], 8)
	binary.LittleEndian.PutUint32(resMap[4:8], uint32(len(resMap)))
	binary.LittleEndian.PutUint32(resMap[8:12], resIDVersionCode)
	binary.LittleEndian.PutUint32(resMap[12:16], resIDVersionName)

	elem := encodeManifestElem(code)
	total := 8 + len(poolChunk) + len(resMap) + len(elem)
	out := make([]byte, 0, total)
	hdr := make([]byte, 8)
	binary.LittleEndian.PutUint16(hdr[0:2], chunkXML)
	binary.LittleEndian.PutUint16(hdr[2:4], 8)
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(total))
	out = append(out, hdr...)
	out = append(out, poolChunk...)
	out = append(out, resMap...)
	out = append(out, elem...)
	return out
}

func encodeUTF8StringPool(list []string) []byte {
	var data bytes.Buffer
	offsets := make([]uint32, len(list))
	for i, s := range list {
		offsets[i] = uint32(data.Len())
		data.WriteByte(byte(len([]rune(s))))
		data.WriteByte(byte(len(s)))
		data.WriteString(s)
		data.WriteByte(0)
	}
	for data.Len()%4 != 0 {
		data.WriteByte(0)
	}
	hdrSize := 28
	stringsStart := hdrSize + len(list)*4
	chunkSize := stringsStart + data.Len()
	out := make([]byte, stringsStart+data.Len())
	binary.LittleEndian.PutUint16(out[0:2], chunkStringPool)
	binary.LittleEndian.PutUint16(out[2:4], uint16(hdrSize))
	binary.LittleEndian.PutUint32(out[4:8], uint32(chunkSize))
	binary.LittleEndian.PutUint32(out[8:12], uint32(len(list)))
	binary.LittleEndian.PutUint32(out[16:20], flagUTF8)
	binary.LittleEndian.PutUint32(out[20:24], uint32(stringsStart))
	for i, off := range offsets {
		binary.LittleEndian.PutUint32(out[hdrSize+i*4:hdrSize+(i+1)*4], off)
	}
	copy(out[stringsStart:], data.Bytes())
	return out
}

func encodeManifestElem(code int) []byte {
	// header(16) + attrExt(20) + 3 attrs(60) = 96
	out := make([]byte, 96)
	binary.LittleEndian.PutUint16(out[0:2], chunkStartElem)
	binary.LittleEndian.PutUint16(out[2:4], 16)
	binary.LittleEndian.PutUint32(out[4:8], 96)
	binary.LittleEndian.PutUint32(out[16:20], 0xffffffff)
	binary.LittleEndian.PutUint32(out[20:24], 3) // "manifest"
	binary.LittleEndian.PutUint16(out[24:26], 20)
	binary.LittleEndian.PutUint16(out[26:28], 20)
	binary.LittleEndian.PutUint16(out[28:30], 3)

	writeAttr := func(slot int, ns, nameIdx, rawIdx uint32, typ byte, val uint32) {
		a := out[36+slot*20 : 56+slot*20]
		binary.LittleEndian.PutUint32(a[0:4], ns)
		binary.LittleEndian.PutUint32(a[4:8], nameIdx)
		binary.LittleEndian.PutUint32(a[8:12], rawIdx)
		binary.LittleEndian.PutUint16(a[12:14], 8)
		a[15] = typ
		binary.LittleEndian.PutUint32(a[16:20], val)
	}
	writeAttr(0, 0, 0, 0xffffffff, attrTypeIntDec, uint32(code))
	writeAttr(1, 0, 1, 5, attrTypeString, 5)
	writeAttr(2, 0xffffffff, 2, 4, attrTypeString, 4)
	return out
}

func buildTestAPKBytes(t *testing.T, axml []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if axml != nil {
		w, err := zw.Create("AndroidManifest.xml")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(axml); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseManifestInfo(t *testing.T) {
	axml := buildTestAXML("com.starveil.app", "1.4.0", 42)
	info, err := ParseManifestInfo(axml)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if info.Code != 42 || info.Name != "1.4.0" || info.Package != "com.starveil.app" {
		t.Fatalf("解析结果不符合预期: %+v", info)
	}
}

func TestInspectZipErrors(t *testing.T) {
	noManifest := buildTestAPKBytes(t, nil)
	if _, err := InspectZip(bytes.NewReader(noManifest), int64(len(noManifest))); err == nil {
		t.Fatal("缺少 AndroidManifest.xml 应报错")
	}
	if _, err := InspectZip(bytes.NewReader([]byte("<html>nope</html>")), 17); err == nil {
		t.Fatal("非 ZIP 内容应报错")
	}
}

func TestInspectRealCompiledAPKsIfPresent(t *testing.T) {
	paths := []struct {
		rel string
		pkg string
	}{
		{"../../../app/build/outputs/apk/release/Starveil-0.1.0-release.apk", "com.starveil.app"},
		{"../../../app/build/outputs/apk/debug/Starveil-0.1.0-debug.apk", "com.starveil.app.debug"},
	}
	for _, tc := range paths {
		p := filepath.FromSlash(tc.rel)
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		stat, err := f.Stat()
		if err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		info, err := InspectZip(f, stat.Size())
		_ = f.Close()
		if err != nil {
			t.Fatalf("%s 解析失败: %v", p, err)
		}
		if info.Code != 1 || info.Name != "0.1.0" || info.Package != tc.pkg {
			t.Fatalf("%s 元信息不符: %+v", p, info)
		}
	}
}

func TestStreamAndInspectWithTLSServer(t *testing.T) {
	apkBytes := buildTestAPKBytes(t, buildTestAXML("com.starveil.app", "2.0.1", 128))
	sum := sha256.Sum256(apkBytes)
	expectedHex := hex.EncodeToString(sum[:])

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html>not apk</html>"))
			return
		}
		w.Header().Set("Content-Type", "application/vnd.android.package-archive")
		_, _ = w.Write(apkBytes)
	}))
	defer srv.Close()

	resp, err := srv.Client().Get(srv.URL + "/starveil.apk")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	var seenProgress bool
	res, err := streamAndInspect(resp, func(downloaded, _ int64) {
		if downloaded > 0 {
			seenProgress = true
		}
	})
	if err != nil {
		t.Fatalf("streamAndInspect 失败: %v", err)
	}
	if !seenProgress || res.Code != 128 || res.Name != "2.0.1" || res.SHA256 != expectedHex || !res.HasContentLength {
		t.Fatalf("校验产物不符: %+v (progress=%v)", res, seenProgress)
	}

	htmlResp, err := srv.Client().Get(srv.URL + "/html")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = htmlResp.Body.Close() }()
	if err := checkAPKResponse(htmlResp); err == nil {
		t.Fatal("HTML 响应应被拦截")
	}
}

func TestValidateHTTPSURLBlocksHTTPAndPrivate(t *testing.T) {
	for _, raw := range []string{
		"http://dl.example.com/app.apk",
		"https://127.0.0.1/app.apk",
		"https://192.168.1.10/app.apk",
		"https://169.254.169.254/latest",
	} {
		if err := ValidateHTTPSURL(raw); err == nil {
			t.Fatalf("%q 应被拒绝", raw)
		}
	}
	if err := ValidateHTTPSURL("https://dl.example.com/starveil-1.0.0.apk"); err != nil {
		t.Fatalf("公网 https 应放行: %v", err)
	}
}
