package iplocation

import (
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

func TestKeySepAfter2(t *testing.T) {
	f := keySepAfter2(',')
	tests := []struct {
		in, key, val string
	}{
		{"1,2,US", "1,2", "US"},
		{"1,2,US,CA", "1,2", "US,CA"},
		{"1,2", "1,2", ""},
		{"1", "1", ""},
	}
	for _, tt := range tests {
		k, v := f([]byte(tt.in))
		if string(k) != tt.key || string(v) != tt.val {
			t.Errorf("keySepAfter2(%q) = %q, %q; want %q, %q", tt.in, k, v, tt.key, tt.val)
		}
	}
}

func TestAnyNumberCompare(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"9", "10", -1},
		{"10", "9", 1},
		{"10", "10", 0},
		{"0a", "0b", -1},
		// zero padding is ignored
		{"01000100", "1000100", 0},
		{"0ff", "100", -1},
		{"0", "", 0},
		// hex digit case is ignored
		{"ABCDEF", "abcdef", 0},
		{"1000100", "10001FF", -1},
		{"a", "9", 1},
	}
	for _, tt := range tests {
		if got := anyNumberCompare([]byte(tt.a), []byte(tt.b)); got != tt.want {
			t.Errorf("anyNumberCompare(%q, %q) = %d; want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestCmpInBetween(t *testing.T) {
	cmp := cmpInBetween(',')
	tests := []struct {
		a, b string
		want int
	}{
		{"5", "10,20", -1},
		{"10", "10,20", 0},
		{"15", "10,20", 0},
		{"20", "10,20", 0},
		{"21", "10,20", 1},
		{"100", "10,20", 1},
		{"15", "invalid", -1},
	}
	for _, tt := range tests {
		if got := cmp([]byte(tt.a), []byte(tt.b)); got != tt.want {
			t.Errorf("cmpInBetween(%q, %q) = %d; want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestIP2Number(t *testing.T) {
	addr := netip.MustParseAddr("1.2.3.4")
	dec, _ := ip2NumberDec(addr)
	if string(dec) != "16909060" {
		t.Errorf("ip2NumberDec = %q", dec)
	}
	hex, _ := ip2NumberHex(addr)
	if string(hex) != "01020304" {
		t.Errorf("ip2NumberHex = %q", hex)
	}
}

func TestUnquote(t *testing.T) {
	tests := map[string]string{
		`"hello"`: "hello",
		`hello`:   "hello",
		`"`:       `"`,
		`"bad`:    `"bad`,
		`"a\"b"`:  `a"b`,
		`"a""b"`:  `a"b`,
		``:        ``,
	}
	for in, want := range tests {
		if got := unquote(in); got != want {
			t.Errorf("unquote(%q) = %q; want %q", in, got, want)
		}
	}
}

type testRecord struct {
	Start   string
	End     string
	Country string
	City    string
}

func TestBytesToStruct(t *testing.T) {
	f, err := bytesToStruct[testRecord](',')
	if err != nil {
		t.Fatal(err)
	}
	var r testRecord
	if err := f([]byte(`1,2,US,"New York, NY"`), &r); err != nil {
		t.Fatal(err)
	}
	want := testRecord{"1", "2", "US", "New York, NY"}
	if r != want {
		t.Errorf("got %+v; want %+v", r, want)
	}

	r = testRecord{}
	if err := f([]byte(`1,2,JP,"Misato, Saitama"`), &r); err != nil {
		t.Fatal(err)
	}
	if r.City != "Misato, Saitama" {
		t.Errorf("quoted field with separator: got %+v", r)
	}

	// A quoted field in the middle keeps the following fields aligned.
	type cityRecord struct {
		Country, City, Lat, Lon string
	}
	fc, err := bytesToStruct[cityRecord](',')
	if err != nil {
		t.Fatal(err)
	}
	var c cityRecord
	if err := fc([]byte(`JP,"Misato, Saitama",35.8437,139.883`), &c); err != nil {
		t.Fatal(err)
	}
	if c != (cityRecord{"JP", "Misato, Saitama", "35.8437", "139.883"}) {
		t.Errorf("got %+v", c)
	}

	type badRecord struct {
		Name string
		Age  int
	}
	if _, err := bytesToStruct[badRecord](','); err == nil {
		t.Error("expected error for a non-string field")
	}
}

func TestDBLookup(t *testing.T) {
	data := "16777216,16777471,AU,Sydney\n" +
		"16909056,16909311,CN,Beijing\n" +
		"134744064,134744319,US,Mountain View\n"
	path := filepath.Join(t.TempDir(), "db.csv")
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	type record struct {
		Country, City string
	}
	db, err := NewDB[record](path, ',', DecRange, 0)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		ip      string
		country string
	}{
		{"1.0.0.1", "AU"},
		{"1.2.3.4", "CN"},
		{"8.8.8.8", "US"},
	}
	for _, tt := range tests {
		r, err := db.Lookup(netip.MustParseAddr(tt.ip))
		if err != nil {
			t.Errorf("Lookup(%s): %v", tt.ip, err)
			continue
		}
		if r.Country != tt.country {
			t.Errorf("Lookup(%s).Country = %q; want %q", tt.ip, r.Country, tt.country)
		}
	}

	if _, err := db.Lookup(netip.MustParseAddr("9.9.9.9")); err == nil {
		t.Error("expected not found error")
	}

	if _, err := NewDB[record](path, ',', RangeKind(99), 0); err == nil {
		t.Error("expected error for unsupported range kind")
	}
}

func TestDBLookupHexUnpadded(t *testing.T) {
	// tdulcet databases store hex numbers without zero padding.
	data := "1000000\t10000ff\tAU\n" +
		"1000100\t10003FF\tCN\n" +
		"8080800\t80808ff\tUS\n" +
		"72727200\t727272ff\tCN\n"
	path := filepath.Join(t.TempDir(), "db.tsv")
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	type record struct {
		Country string
	}
	db, err := NewDB[record](path, '\t', HexRange, 0)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		ip      string
		country string
	}{
		{"1.0.0.1", "AU"},
		{"1.0.1.5", "CN"},
		{"1.0.3.255", "CN"},
		{"8.8.8.8", "US"},
		{"114.114.114.114", "CN"},
	}
	for _, tt := range tests {
		r, err := db.Lookup(netip.MustParseAddr(tt.ip))
		if err != nil {
			t.Errorf("Lookup(%s): %v", tt.ip, err)
			continue
		}
		if r.Country != tt.country {
			t.Errorf("Lookup(%s).Country = %q; want %q", tt.ip, r.Country, tt.country)
		}
	}
}
