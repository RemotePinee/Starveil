package apk

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	maxPlistBytes        = 4 << 20
	bplistHeaderLen      = 8
	bplistTrailerLen     = 32
	bplistMaxObjectCount = 100_000
	bplistMagicHeader    = "bplist00"
)

var (
	errNoInfoPlist     = errors.New("安装包缺少 AndroidManifest.xml 或 Payload/*.app/Info.plist")
	errInvalidPlist    = errors.New("ipa 描述文件 Info.plist 格式不合法")
	errNoBundleVersion = errors.New("未能从 IPA 解析出有效的 CFBundleVersion（需为正整数）")
)

func isIPAInfoPlistPath(name string) bool {
	parts := strings.Split(name, "/")
	return len(parts) == 3 &&
		parts[0] == "Payload" &&
		strings.HasSuffix(parts[1], ".app") &&
		parts[2] == "Info.plist"
}

func readIPAInfoPlistFile(f *zip.File) (Info, error) {
	rc, err := f.Open()
	if err != nil {
		return Info{}, fmt.Errorf("读取 Info.plist 失败: %w", err)
	}
	defer func() { _ = rc.Close() }()
	raw, err := io.ReadAll(io.LimitReader(rc, maxPlistBytes+1))
	if err != nil {
		return Info{}, fmt.Errorf("解压 Info.plist 失败: %w", err)
	}
	if len(raw) > maxPlistBytes {
		return Info{}, fmt.Errorf("ipa 描述文件 Info.plist 体积异常，已拒绝解析")
	}
	return ParseIPAInfoPlist(raw)
}

// ParseIPAInfoPlist 解析 IPA 内置的 Info.plist（兼容 XML 与 Apple bplist00 二进制格式）。
func ParseIPAInfoPlist(data []byte) (Info, error) {
	var fields map[string]string
	var err error
	if len(data) >= len(bplistMagicHeader) && string(data[:len(bplistMagicHeader)]) == bplistMagicHeader {
		fields, err = parseBinaryPlistRootStrings(data)
	} else {
		fields, err = parseXMLPlistRootStrings(data)
	}
	if err != nil {
		return Info{}, err
	}
	code := parsePositiveBuildInt(fields["CFBundleVersion"])
	if code <= 0 {
		return Info{}, errNoBundleVersion
	}
	return Info{
		Code:    code,
		Name:    strings.TrimSpace(fields["CFBundleShortVersionString"]),
		Package: strings.TrimSpace(fields["CFBundleIdentifier"]),
	}, nil
}

func parsePositiveBuildInt(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0
	}
	if n, err := strconv.Atoi(trimmed); err == nil && n > 0 {
		return n
	}
	return 0
}

func parseXMLPlistRootStrings(data []byte) (map[string]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dictDepth := 0
	currentKey := ""
	out := make(map[string]string, 8)
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errInvalidPlist, err)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			dictDepth, currentKey = handleXMLStart(dec, el, dictDepth, currentKey, out)
		case xml.EndElement:
			if el.Name.Local == "dict" && dictDepth > 0 {
				dictDepth--
			}
		}
	}
	if len(out) == 0 {
		return nil, errInvalidPlist
	}
	return out, nil
}

func handleXMLStart(
	dec *xml.Decoder,
	el xml.StartElement,
	dictDepth int,
	currentKey string,
	out map[string]string,
) (int, string) {
	switch el.Name.Local {
	case "dict":
		return dictDepth + 1, ""
	case "key":
		if dictDepth == 1 {
			var k string
			if dec.DecodeElement(&k, &el) == nil {
				return dictDepth, strings.TrimSpace(k)
			}
		}
	case "string", "integer":
		if dictDepth == 1 && currentKey != "" {
			var v string
			if dec.DecodeElement(&v, &el) == nil {
				out[currentKey] = strings.TrimSpace(v)
			}
			return dictDepth, ""
		}
	default:
		if dictDepth == 1 && currentKey != "" {
			return dictDepth, ""
		}
	}
	return dictDepth, currentKey
}

type bplistReader struct {
	data         []byte
	offsetSize   int
	objRefSize   int
	numObjects   int
	topObject    int
	offsetTable  int
	offsetsCache []int
}

func parseBinaryPlistRootStrings(data []byte) (map[string]string, error) {
	r, err := newBPlistReader(data)
	if err != nil {
		return nil, err
	}
	return r.readRootDictStrings()
}

func newBPlistReader(data []byte) (*bplistReader, error) {
	if len(data) < bplistHeaderLen+bplistTrailerLen {
		return nil, errInvalidPlist
	}
	tr := data[len(data)-bplistTrailerLen:]
	offsetSize := int(tr[6])
	objRefSize := int(tr[7])
	numObjU64 := binary.BigEndian.Uint64(tr[8:16])
	topObjU64 := binary.BigEndian.Uint64(tr[16:24])
	offTableU64 := binary.BigEndian.Uint64(tr[24:32])

	if !validBPlistSize(offsetSize) || !validBPlistSize(objRefSize) {
		return nil, errInvalidPlist
	}
	if numObjU64 == 0 || numObjU64 > bplistMaxObjectCount || topObjU64 >= numObjU64 {
		return nil, errInvalidPlist
	}
	tableBytes := numObjU64 * uint64(offsetSize)
	if offTableU64 < bplistHeaderLen || offTableU64+tableBytes > uint64(len(data)-bplistTrailerLen) {
		return nil, errInvalidPlist
	}
	r := &bplistReader{
		data:         data,
		offsetSize:   offsetSize,
		objRefSize:   objRefSize,
		numObjects:   int(numObjU64),
		topObject:    int(topObjU64),
		offsetTable:  int(offTableU64),
		offsetsCache: make([]int, int(numObjU64)),
	}
	for i := 0; i < r.numObjects; i++ {
		off := r.readUint(r.offsetTable+i*r.offsetSize, r.offsetSize)
		if off < bplistHeaderLen || off >= r.offsetTable {
			return nil, errInvalidPlist
		}
		r.offsetsCache[i] = off
	}
	return r, nil
}

func validBPlistSize(n int) bool {
	return n == 1 || n == 2 || n == 4 || n == 8
}

func (r *bplistReader) readRootDictStrings() (map[string]string, error) {
	pos := r.offsetsCache[r.topObject]
	marker := r.data[pos]
	if marker>>4 != 0x0D {
		return nil, errInvalidPlist
	}
	count, bodyStart, err := r.readLength(pos, marker&0x0F)
	if err != nil {
		return nil, err
	}
	pairsBytes := count * 2 * r.objRefSize
	if count < 0 || bodyStart+pairsBytes > r.offsetTable {
		return nil, errInvalidPlist
	}
	out := make(map[string]string, count)
	valBase := bodyStart + count*r.objRefSize
	for i := 0; i < count; i++ {
		kRef := r.readUint(bodyStart+i*r.objRefSize, r.objRefSize)
		vRef := r.readUint(valBase+i*r.objRefSize, r.objRefSize)
		if kRef < 0 || kRef >= r.numObjects || vRef < 0 || vRef >= r.numObjects {
			continue
		}
		if key, ok := r.readStringOrInt(kRef); ok {
			if val, vok := r.readStringOrInt(vRef); vok {
				out[key] = val
			}
		}
	}
	return out, nil
}

func (r *bplistReader) readStringOrInt(objIdx int) (string, bool) {
	pos := r.offsetsCache[objIdx]
	marker := r.data[pos]
	kind := marker >> 4
	info := marker & 0x0F
	switch kind {
	case 0x01: // integer
		byteCount := 1 << info
		if byteCount > 8 || pos+1+byteCount > r.offsetTable {
			return "", false
		}
		return strconv.FormatInt(r.readSignedInt(pos+1, byteCount), 10), true
	case 0x05: // ASCII string
		length, start, err := r.readLength(pos, info)
		if err != nil || start+length > r.offsetTable {
			return "", false
		}
		return string(r.data[start : start+length]), true
	case 0x06: // UTF-16BE string
		charCount, start, err := r.readLength(pos, info)
		if err != nil || start+charCount*2 > r.offsetTable {
			return "", false
		}
		units := make([]uint16, charCount)
		for i := 0; i < charCount; i++ {
			units[i] = binary.BigEndian.Uint16(r.data[start+i*2 : start+i*2+2])
		}
		return string(utf16.Decode(units)), true
	default:
		return "", false
	}
}

func (r *bplistReader) readLength(pos int, info byte) (int, int, error) {
	if info < 0x0F {
		return int(info), pos + 1, nil
	}
	if pos+2 > r.offsetTable {
		return 0, 0, errInvalidPlist
	}
	intMarker := r.data[pos+1]
	if intMarker>>4 != 0x01 {
		return 0, 0, errInvalidPlist
	}
	byteCount := 1 << (intMarker & 0x0F)
	if byteCount > 8 || pos+2+byteCount > r.offsetTable {
		return 0, 0, errInvalidPlist
	}
	val := r.readUint(pos+2, byteCount)
	if val < 0 || val > maxPlistBytes {
		return 0, 0, errInvalidPlist
	}
	return val, pos + 2 + byteCount, nil
}

func (r *bplistReader) readUint(pos, size int) int {
	var v uint64
	for i := 0; i < size; i++ {
		v = (v << 8) | uint64(r.data[pos+i])
	}
	if v > math.MaxInt {
		return -1
	}
	return int(v)
}

func (r *bplistReader) readSignedInt(pos, size int) int64 {
	var u uint64
	for i := 0; i < size; i++ {
		u = (u << 8) | uint64(r.data[pos+i])
	}
	if size == 8 {
		return int64(u)
	}
	return int64(u)
}
