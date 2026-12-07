package apk

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"testing"
)

func buildZipWithFile(t *testing.T, path string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(path)
	if err != nil {
		t.Fatalf("create zip entry: %v", err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatalf("write zip entry: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestInspectZipParsesXMLPlistIPA(t *testing.T) {
	plist := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
  <key>CFBundleIdentifier</key>
  <string>com.starveil.ios</string>
  <key>CFBundleShortVersionString</key>
  <string>1.2.0</string>
  <key>CFBundleVersion</key>
  <string>12</string>
  <key>NSAppTransportSecurity</key>
  <dict>
    <key>CFBundleVersion</key>
    <string>999</string>
  </dict>
</dict>
</plist>`)
	archive := buildZipWithFile(t, "Payload/Starveil.app/Info.plist", plist)
	info, err := InspectZip(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("InspectZip failed: %v", err)
	}
	if info.Code != 12 || info.Name != "1.2.0" || info.Package != "com.starveil.ios" {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func buildMinimalBPlist(t *testing.T, pairs [][2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.WriteString("bplist00")

	n := len(pairs)
	// object 0: root dict; objects 1..n: keys; objects n+1..2n: values
	offsets := make([]int, 1+2*n)
	offsets[0] = buf.Len()
	buf.WriteByte(0xD0 | byte(n))
	for i := 0; i < n; i++ {
		buf.WriteByte(byte(1 + i))
	}
	for i := 0; i < n; i++ {
		buf.WriteByte(byte(1 + n + i))
	}
	writeASCIIStr := func(s string) int {
		pos := buf.Len()
		if len(s) < 15 {
			buf.WriteByte(0x50 | byte(len(s)))
		} else {
			buf.WriteByte(0x5F)
			buf.WriteByte(0x10)
			buf.WriteByte(byte(len(s)))
		}
		buf.WriteString(s)
		return pos
	}
	for i, p := range pairs {
		offsets[1+i] = writeASCIIStr(p[0])
	}
	for i, p := range pairs {
		offsets[1+n+i] = writeASCIIStr(p[1])
	}
	offTable := uint64(buf.Len())
	for _, off := range offsets {
		_ = binary.Write(&buf, binary.BigEndian, uint16(off))
	}
	var trailer [32]byte
	trailer[6] = 2 // offsetSize
	trailer[7] = 1 // objRefSize
	binary.BigEndian.PutUint64(trailer[8:16], uint64(len(offsets)))
	binary.BigEndian.PutUint64(trailer[16:24], 0)
	binary.BigEndian.PutUint64(trailer[24:32], offTable)
	buf.Write(trailer[:])
	return buf.Bytes()
}

func TestParseIPAInfoPlistSupportsBinaryPlistAndRejectsCorrupt(t *testing.T) {
	bp := buildMinimalBPlist(t, [][2]string{
		{"CFBundleIdentifier", "com.starveil.ios"},
		{"CFBundleShortVersionString", "2.0.1"},
		{"CFBundleVersion", "21"},
	})
	info, err := ParseIPAInfoPlist(bp)
	if err != nil {
		t.Fatalf("ParseIPAInfoPlist bplist failed: %v", err)
	}
	if info.Code != 21 || info.Name != "2.0.1" || info.Package != "com.starveil.ios" {
		t.Fatalf("unexpected bplist info: %+v", info)
	}

	if _, err := ParseIPAInfoPlist([]byte("bplist00truncated")); err == nil {
		t.Fatal("expected error for truncated bplist")
	}
}
