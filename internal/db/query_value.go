package db

import (
	"encoding/hex"
	"fmt"
	"golang.org/x/text/encoding/simplifiedchinese"
	"strings"
	"unicode"
	"unicode/utf8"
)

// normalizeQueryValue normalizes driver-returned values for UI/JSON transport.
// 当前主要处理 []byte：如果是可读文本则转为 string，否则转为十六进制字符串，避免前端出现“空白值”。
func normalizeQueryValue(v interface{}) interface{} {
	return normalizeQueryValueWithDBType(v, "")
}

func normalizeQueryValueWithDBType(v interface{}, databaseTypeName string) interface{} {
	if b, ok := v.([]byte); ok {
		return bytesToDisplayValue(false, b, databaseTypeName)
	}
	return v
}

func normalizeQueryValueWithDBTypeV2(useUGBK bool, v interface{}, databaseTypeName string) interface{} {
	if b, ok := v.([]byte); ok {
		return bytesToDisplayValue(useUGBK, b, databaseTypeName)
	}
	return v
}

func _Utf8ToRawBytes(c []byte) []byte {
	l := len(c)
	var gbk []byte
	for i := 0; i < l; i++ {
		if c[i] < 128 {
			gbk = append(gbk, c[i])
		} else if i+1 < l {
			v := (c[i]&0x3)<<6 + c[i+1]&0x3f //gbk部分字节被utf8编码
			gbk = append(gbk, v)
			i++
		} else {
			//utf8 error
		}
	}
	return gbk
}
func _GbkToUtf8(s []byte) []byte {
	d, e := simplifiedchinese.GB18030.NewDecoder().Bytes(s)
	if e != nil {
		return nil
	}
	return d
}
func _UGBKToUtf8(c []byte) []byte {
	tmp := _Utf8ToRawBytes(c)
	if len(tmp) != 0 {
		nn := _GbkToUtf8(tmp)
		return nn
	}
	return []byte{}
}

func _Utf8ToGBK(s []byte) []byte {
	b, err := simplifiedchinese.GB18030.NewEncoder().Bytes(s)
	if err != nil {
		return nil
	}
	return b
}
func _Utf8ToUGBK(s []byte) []byte {
	c := _Utf8ToGBK(s)
	var ugbk []byte
	l := len(c)
	for i := 0; i < l; i++ {
		if c[i] < 128 {
			ugbk = append(ugbk, c[i])
		} else {
			ugbk = append(ugbk, 0xC0|(c[i]>>6))
			ugbk = append(ugbk, 0x80|(c[i]&0x3f))
		}
	}
	return ugbk
}

func _isStringColumnType(baseColumnType string) bool {
	switch baseColumnType {
	case "char", "CHAR", "varchar", "VARCHAR",
		"text", "TEXT", "tinytext", "TINYTEXT", "mediumtext", "MEDIUMTEXT", "longtext", "LONGTEXT":
		return true
	default:
		return false
	}
}
func bytesToDisplayValue(useUGBK bool, b []byte, databaseTypeName string) interface{} {
	if b == nil {
		return nil
	}
	if len(b) == 0 {
		return ""
	}

	dbType := strings.ToUpper(strings.TrimSpace(databaseTypeName))
	if isBitLikeDBType(dbType) {
		if u, ok := bytesToUint64(b); ok {
			// JS number precision is limited; keep large bitmasks as string.
			const maxSafeInteger = 9007199254740991 // 2^53 - 1
			if u <= maxSafeInteger {
				return int64(u)
			}
			return fmt.Sprintf("%d", u)
		}
	}
	if useUGBK && _isStringColumnType(dbType) {
		b = _UGBKToUtf8(b)
	}
	if utf8.Valid(b) {
		s := string(b)
		if isMostlyPrintable(s) {
			return s
		}
	}

	// Fallback: some drivers return BIT(1) as []byte{0} / []byte{1} without type info.
	if dbType == "" && len(b) == 1 && (b[0] == 0 || b[0] == 1) {
		return int64(b[0])
	}

	return bytesToReadableString(b)
}

func bytesToReadableString(b []byte) interface{} {
	if b == nil {
		return nil
	}
	if len(b) == 0 {
		return ""
	}
	return "0x" + hex.EncodeToString(b)
}

func isBitLikeDBType(typeName string) bool {
	if typeName == "" {
		return false
	}
	switch typeName {
	case "BIT", "VARBIT":
		return true
	default:
	}
	return strings.HasPrefix(typeName, "BIT")
}

func bytesToUint64(b []byte) (uint64, bool) {
	if len(b) == 0 || len(b) > 8 {
		return 0, false
	}
	var u uint64
	for _, v := range b {
		u = (u << 8) | uint64(v)
	}
	return u, true
}

func isMostlyPrintable(s string) bool {
	if s == "" {
		return true
	}

	total := 0
	printable := 0
	for _, r := range s {
		total++
		switch r {
		case '\n', '\r', '\t':
			printable++
			continue
		default:
		}
		if unicode.IsPrint(r) {
			printable++
		}
	}

	// 允许少量不可见字符，避免把正常文本误判为二进制。
	return printable*100 >= total*90
}
