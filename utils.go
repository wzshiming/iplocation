package iplocation

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/netip"
	"reflect"
	"strconv"
	"strings"
	"unsafe"
)

func keySepAfter2(s byte) func(a []byte) ([]byte, []byte) {
	return func(a []byte) ([]byte, []byte) {
		i := bytes.IndexByte(a, s)
		if i == -1 {
			return a, nil
		}
		j := bytes.IndexByte(a[i+1:], s)
		if j == -1 {
			return a, nil
		}
		return a[:i+j+1], a[i+j+2:]
	}
}

// trimLeadingZeros removes leading '0' characters so that numbers with and
// without zero padding (e.g. "01000100" and "1000100") compare as equal.
func trimLeadingZeros(a []byte) []byte {
	for len(a) > 0 && a[0] == '0' {
		a = a[1:]
	}
	return a
}

// lowerHexDigit folds the ASCII letters A-F to a-f, leaving digits unchanged.
func lowerHexDigit(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func keySepAfter1(s byte) func(a []byte) ([]byte, []byte) {
	return func(a []byte) ([]byte, []byte) {
		i := bytes.IndexByte(a, s)
		if i == -1 {
			return a, nil
		}
		return a[:i], a[i+1:]
	}
}

// ip2Raw encodes the address as its raw 4 or 16 bytes,
// which is decoded again by cmpAddrInBetween and cmpAddrInPrefix.
func ip2Raw(addr netip.Addr) ([]byte, error) {
	return addr.Unmap().AsSlice(), nil
}

// cmpAddrInBetween compares a raw address to a "start<sep>end" key of IP
// addresses. IPv4 sorts before IPv6, so a file may hold both families.
// A key that is not an IP range (e.g. a CSV header) sorts before every address.
func cmpAddrInBetween(s byte) func(a, b []byte) int {
	return func(a, b []byte) int {
		addr, ok := netip.AddrFromSlice(a)
		if !ok {
			return -1
		}
		i := bytes.IndexByte(b, s)
		if i == -1 {
			return 1
		}
		start, err := netip.ParseAddr(bytes2String(b[:i]))
		if err != nil {
			return 1
		}
		if addr.Compare(start) < 0 {
			return -1
		}
		end, err := netip.ParseAddr(bytes2String(b[i+1:]))
		if err != nil {
			return 1
		}
		if addr.Compare(end) > 0 {
			return 1
		}
		return 0
	}
}

// cmpAddrInPrefix compares a raw address to a CIDR prefix key.
// A key that is not a prefix (e.g. a CSV header) sorts before every address.
func cmpAddrInPrefix(a, b []byte) int {
	addr, ok := netip.AddrFromSlice(a)
	if !ok {
		return -1
	}
	prefix, err := netip.ParsePrefix(bytes2String(b))
	if err != nil {
		return 1
	}
	if prefix.Contains(addr) {
		return 0
	}
	return addr.Compare(prefix.Masked().Addr())
}

// anyNumberCompare compares two unsigned decimal or hexadecimal numbers
// encoded as text. Leading zeros and the letter case of hex digits are ignored,
// so data files that are zero padded or upper case match the generated keys.
func anyNumberCompare(a, b []byte) int {
	a = trimLeadingZeros(a)
	b = trimLeadingZeros(b)
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}

	for i := range a {
		ca, cb := lowerHexDigit(a[i]), lowerHexDigit(b[i])
		if ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
	}
	return 0
}

func cmpInBetween(s byte) func(a, b []byte) int {
	return func(a, b []byte) int {
		i := bytes.IndexByte(b, s)
		if i == -1 {
			return -1
		}

		ac := anyNumberCompare(a, b[:i])
		if ac == -1 {
			return -1
		}

		bc := anyNumberCompare(a, b[i+1:])
		if bc == 1 {
			return 1
		}

		return 0
	}
}

func ip2NumberDec(addr netip.Addr) ([]byte, error) {
	if addr.Is4() {
		b := addr.As4()
		n := uint64(b[0])<<24 | uint64(b[1])<<16 | uint64(b[2])<<8 | uint64(b[3])
		return strconv.AppendUint(nil, n, 10), nil
	}
	bi := big.NewInt(0)
	bi.SetBytes(addr.AsSlice())
	return strings2Bytes(bi.String()), nil
}

func ip2NumberHex(addr netip.Addr) ([]byte, error) {
	return strings2Bytes(hex.EncodeToString(addr.AsSlice())), nil
}

// bytesToStruct returns a function that splits a line into the string
// fields of the struct T. The struct is checked once, not on every line.
func bytesToStruct[T any](s byte) (func(b []byte, v *T) error, error) {
	typ := reflect.TypeOf((*T)(nil)).Elem()
	if typ.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%s is not a struct", typ)
	}
	n := typ.NumField()
	for i := 0; i < n; i++ {
		f := typ.Field(i)
		if f.Type.Kind() != reflect.String {
			return nil, fmt.Errorf("field %s of %s is not a string", f.Name, typ)
		}
		if !f.IsExported() {
			return nil, fmt.Errorf("field %s of %s is not exported", f.Name, typ)
		}
	}
	return func(b []byte, v *T) error {
		if v == nil {
			return errors.New("nil pointer")
		}
		val := reflect.ValueOf(v).Elem()
		for i, item := range splitFields(b, s, n) {
			val.Field(i).SetString(unquote(bytes2String(item)))
		}
		return nil
	}, nil
}

// splitFields splits b into at most n fields separated by sep.
// A separator inside a double quoted field does not split it,
// so CSV values such as "Misato, Saitama" are kept whole.
func splitFields(b []byte, sep byte, n int) [][]byte {
	if n <= 0 {
		return nil
	}
	fields := make([][]byte, 0, n)
	start := 0
	inQuote := false
	for i := 0; i < len(b) && len(fields) < n-1; i++ {
		switch b[i] {
		case '"':
			// A quote only opens a quoted field at the start of the field.
			if inQuote || i == start {
				inQuote = !inQuote
			}
		case sep:
			if !inQuote {
				fields = append(fields, b[start:i])
				start = i + 1
			}
		}
	}
	return append(fields, b[start:])
}

func unquote(s string) string {
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return s
	}

	ns, err := strconv.Unquote(s)
	if err == nil {
		return ns
	}

	// CSV style quoting, where a quote is escaped by doubling it.
	inner := s[1 : len(s)-1]
	if strings.Contains(strings.ReplaceAll(inner, `""`, ""), `"`) {
		return s
	}
	return strings.ReplaceAll(inner, `""`, `"`)
}

func bytes2String(b []byte) string {
	return *(*string)(unsafe.Pointer(&b))
}

func strings2Bytes(b string) []byte {
	return *(*[]byte)(unsafe.Pointer(&b))
}
