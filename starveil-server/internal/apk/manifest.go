// Package apk 解析 Android APK 安装包的压缩包清单与安全流式校验信息。
package apk

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"unicode/utf16"
)

// Info 是从 APK 的 AndroidManifest.xml 提取的核心发版元信息。
type Info struct {
	Code    int    `json:"code"`
	Name    string `json:"name"`
	Package string `json:"package"`
}

const (
	chunkXML        uint16 = 0x0003
	chunkStringPool uint16 = 0x0001
	chunkResMap     uint16 = 0x0180
	chunkStartElem  uint16 = 0x0102

	flagUTF8 uint32 = 1 << 8

	resIDVersionCode uint32 = 0x0101021b
	resIDVersionName uint32 = 0x0101021c

	attrTypeRef    byte = 0x01
	attrTypeString byte = 0x03
	attrTypeIntDec byte = 0x10
	attrTypeIntHex byte = 0x11

	maxManifestBytes = 8 << 20
	minAttrSize      = 20
)

var (
	errInvalidAXML   = errors.New("AndroidManifest.xml 不是合法的二进制清单")
	errNoVersionCode = errors.New("未能从安装包解析出有效的 versionCode")
)

// InspectZip 从已打开的 APK/IPA ZIP 读取并解析 AndroidManifest.xml 或 Payload/*.app/Info.plist。
func InspectZip(r io.ReaderAt, size int64) (Info, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return Info{}, fmt.Errorf("安装包不是有效的 APK/IPA 归档: %w", err)
	}
	var ipaPlist *zip.File
	for _, f := range zr.File {
		if f.Name == "AndroidManifest.xml" {
			return readManifestFile(f)
		}
		if ipaPlist == nil && isIPAInfoPlistPath(f.Name) {
			ipaPlist = f
		}
	}
	if ipaPlist != nil {
		return readIPAInfoPlistFile(ipaPlist)
	}
	return Info{}, errNoInfoPlist
}

func readManifestFile(f *zip.File) (Info, error) {
	rc, err := f.Open()
	if err != nil {
		return Info{}, fmt.Errorf("读取 AndroidManifest.xml 失败: %w", err)
	}
	defer func() { _ = rc.Close() }()
	raw, err := io.ReadAll(io.LimitReader(rc, maxManifestBytes+1))
	if err != nil {
		return Info{}, fmt.Errorf("解压 AndroidManifest.xml 失败: %w", err)
	}
	if len(raw) > maxManifestBytes {
		return Info{}, fmt.Errorf("AndroidManifest.xml 体积异常，已拒绝解析")
	}
	return ParseManifestInfo(raw)
}

// ParseManifestInfo 解析编译后的 Android 二进制 XML（AXML），抽取 versionCode / versionName / package。
func ParseManifestInfo(data []byte) (Info, error) {
	if len(data) < 8 || binary.LittleEndian.Uint16(data[0:2]) != chunkXML {
		return Info{}, errInvalidAXML
	}
	hdrSize := int(binary.LittleEndian.Uint16(data[2:4]))
	total := int(binary.LittleEndian.Uint32(data[4:8]))
	if hdrSize < 8 || total > len(data) || hdrSize > total {
		return Info{}, errInvalidAXML
	}
	return walkXMLChunks(data[hdrSize:total])
}

func walkXMLChunks(body []byte) (Info, error) {
	var stringsPool []string
	var resIDs []uint32

	for off := 0; off+8 <= len(body); {
		ctype := binary.LittleEndian.Uint16(body[off : off+2])
		chdr := int(binary.LittleEndian.Uint16(body[off+2 : off+4]))
		csize := int(binary.LittleEndian.Uint32(body[off+4 : off+8]))
		if chdr < 8 || csize < chdr || off+csize > len(body) {
			return Info{}, errInvalidAXML
		}
		chunk := body[off : off+csize]
		switch ctype {
		case chunkStringPool:
			pool, err := parseStringPool(chunk)
			if err != nil {
				return Info{}, err
			}
			stringsPool = pool
		case chunkResMap:
			resIDs = parseResMap(chunk[chdr:])
		case chunkStartElem:
			if info, found, err := tryParseManifestElem(chunk, chdr, stringsPool, resIDs); err != nil {
				return Info{}, err
			} else if found {
				return info, nil
			}
		}
		off += csize
	}
	return Info{}, errInvalidAXML
}

func parseResMap(payload []byte) []uint32 {
	count := len(payload) / 4
	out := make([]uint32, count)
	for i := range count {
		out[i] = binary.LittleEndian.Uint32(payload[i*4 : i*4+4])
	}
	return out
}

func parseStringPool(chunk []byte) ([]string, error) {
	if len(chunk) < 28 {
		return nil, errInvalidAXML
	}
	hdr := int(binary.LittleEndian.Uint16(chunk[2:4]))
	count := int(binary.LittleEndian.Uint32(chunk[8:12]))
	flags := binary.LittleEndian.Uint32(chunk[16:20])
	stringsStart := int(binary.LittleEndian.Uint32(chunk[20:24]))
	if stringsStart < hdr || stringsStart > len(chunk) || hdr+count*4 > stringsStart {
		return nil, errInvalidAXML
	}
	utf8Mode := (flags & flagUTF8) != 0
	out := make([]string, count)
	for i := range count {
		rel := int(binary.LittleEndian.Uint32(chunk[hdr+i*4 : hdr+i*4+4]))
		pos := stringsStart + rel
		if pos < stringsStart || pos >= len(chunk) {
			return nil, errInvalidAXML
		}
		s, err := decodePoolString(chunk[pos:], utf8Mode)
		if err != nil {
			return nil, err
		}
		out[i] = s
	}
	return out, nil
}

func decodePoolString(buf []byte, utf8Mode bool) (string, error) {
	if utf8Mode {
		pos := 0
		if _, ok := readLen8(buf, &pos); !ok {
			return "", errInvalidAXML
		}
		byteLen, ok := readLen8(buf, &pos)
		if !ok || pos+byteLen > len(buf) {
			return "", errInvalidAXML
		}
		return string(buf[pos : pos+byteLen]), nil
	}
	pos := 0
	charLen, ok := readLen16(buf, &pos)
	if !ok || pos+charLen*2 > len(buf) {
		return "", errInvalidAXML
	}
	units := make([]uint16, charLen)
	for i := range charLen {
		units[i] = binary.LittleEndian.Uint16(buf[pos+i*2 : pos+i*2+2])
	}
	return string(utf16.Decode(units)), nil
}

func readLen8(buf []byte, pos *int) (int, bool) {
	if *pos >= len(buf) {
		return 0, false
	}
	hi := int(buf[*pos])
	*pos++
	if hi&0x80 == 0 {
		return hi, true
	}
	if *pos >= len(buf) {
		return 0, false
	}
	lo := int(buf[*pos])
	*pos++
	return ((hi & 0x7f) << 8) | lo, true
}

func readLen16(buf []byte, pos *int) (int, bool) {
	if *pos+2 > len(buf) {
		return 0, false
	}
	hi := int(binary.LittleEndian.Uint16(buf[*pos : *pos+2]))
	*pos += 2
	if hi&0x8000 == 0 {
		return hi, true
	}
	if *pos+2 > len(buf) {
		return 0, false
	}
	lo := int(binary.LittleEndian.Uint16(buf[*pos : *pos+2]))
	*pos += 2
	return ((hi & 0x7fff) << 16) | lo, true
}

func tryParseManifestElem(chunk []byte, hdr int, pool []string, resIDs []uint32) (Info, bool, error) {
	if hdr+20 > len(chunk) {
		return Info{}, false, errInvalidAXML
	}
	elemNameIdx := int(int32(binary.LittleEndian.Uint32(chunk[hdr+4 : hdr+8])))
	if poolString(pool, elemNameIdx) != "manifest" {
		return Info{}, false, nil
	}
	attrStart := int(binary.LittleEndian.Uint16(chunk[hdr+8 : hdr+10]))
	attrSize := int(binary.LittleEndian.Uint16(chunk[hdr+10 : hdr+12]))
	attrCount := int(binary.LittleEndian.Uint16(chunk[hdr+12 : hdr+14]))
	base := hdr + attrStart
	if attrSize < minAttrSize || base < hdr || base+attrCount*attrSize > len(chunk) {
		return Info{}, false, errInvalidAXML
	}

	var info Info
	for i := range attrCount {
		applyManifestAttr(&info, chunk[base+i*attrSize:base+(i+1)*attrSize], pool, resIDs)
	}
	if info.Code <= 0 {
		return Info{}, false, errNoVersionCode
	}
	return info, true, nil
}

func applyManifestAttr(info *Info, attr []byte, pool []string, resIDs []uint32) { //nolint:cyclop // 基线遗留复杂度；拆分属业务重构，另排任务，本次不动业务逻辑
	ns := int32(binary.LittleEndian.Uint32(attr[0:4]))
	nameIdx := int(int32(binary.LittleEndian.Uint32(attr[4:8])))
	rawIdx := int(int32(binary.LittleEndian.Uint32(attr[8:12])))
	dataType := attr[15]
	data := binary.LittleEndian.Uint32(attr[16:20])

	resID := uint32(0)
	if nameIdx >= 0 && nameIdx < len(resIDs) {
		resID = resIDs[nameIdx]
	}
	attrName := poolString(pool, nameIdx)

	switch {
	case resID == resIDVersionCode || attrName == "versionCode":
		if dataType == attrTypeIntDec || dataType == attrTypeIntHex {
			info.Code = int(int32(data))
		}
	case resID == resIDVersionName || attrName == "versionName":
		if dataType == attrTypeString {
			info.Name = poolString(pool, int(int32(data)))
		} else if dataType != attrTypeRef && rawIdx >= 0 {
			info.Name = poolString(pool, rawIdx)
		}
	case ns == -1 && attrName == "package":
		if dataType == attrTypeString {
			info.Package = poolString(pool, int(int32(data)))
		} else if rawIdx >= 0 {
			info.Package = poolString(pool, rawIdx)
		}
	}
}

func poolString(pool []string, idx int) string {
	if idx < 0 || idx >= len(pool) {
		return ""
	}
	return pool[idx]
}
