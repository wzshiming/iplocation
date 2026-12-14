package iplocation

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCIDRCSVToRawRange(t *testing.T) {
	in := "network,asn,name\n" +
		"10.0.0.0/8,1,\"Big, Inc.\"\n" +
		"10.1.0.0/16,2,Mid\n" +
		"10.1.2.0/24,3,Small\n" +
		"10.0.0.0/9,1,\"Big, Inc.\"\n" + // same value as parent: merged
		"1.0.0.0/24,4,One\n" + // unsorted
		"1.0.1.5,5,Host\n" + // single address
		"255.255.255.0/24,6,Last\n" +
		"2001:db8::/32,7,V6\n" +
		"2001:db8:1::/48,8,V6 child\n" +
		"2001:db8:1::/48,9,V6 dup\n" // duplicate: last one wins
	want := strings.Join([]string{
		"1.0.0.0\t1.0.0.255\t4\tOne",
		"1.0.1.5\t1.0.1.5\t5\tHost",
		"10.0.0.0\t10.0.255.255\t1\tBig, Inc.",
		"10.1.0.0\t10.1.1.255\t2\tMid",
		"10.1.2.0\t10.1.2.255\t3\tSmall",
		"10.1.3.0\t10.1.255.255\t2\tMid",
		"10.2.0.0\t10.255.255.255\t1\tBig, Inc.",
		"255.255.255.0\t255.255.255.255\t6\tLast",
		"2001:db8::\t2001:db8:0:ffff:ffff:ffff:ffff:ffff\t7\tV6",
		"2001:db8:1::\t2001:db8:1:ffff:ffff:ffff:ffff:ffff\t9\tV6 dup",
		"2001:db8:2::\t2001:db8:ffff:ffff:ffff:ffff:ffff:ffff\t7\tV6",
	}, "\n") + "\n"

	var out strings.Builder
	if err := CIDRCSVToRawRange(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestDBLookupRawRange(t *testing.T) {
	data := "start\tend\tcountry\n" +
		"1.0.0.0\t1.0.0.255\tAU\n" +
		"1.0.1.0\t1.0.3.255\tCN\n" +
		"8.8.8.0\t8.8.8.255\tUS\n" +
		"2001:200::\t2001:200:ffff:ffff:ffff:ffff:ffff:ffff\tJP\n" +
		"2001:4860::\t2001:4860:ffff:ffff:ffff:ffff:ffff:ffff\tUS\n"
	path := filepath.Join(t.TempDir(), "db.tsv")
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	type record struct {
		Country string
	}
	db, err := NewDB[record](path, '\t', RawRange, 0)
	if err != nil {
		t.Fatal(err)
	}
	testLookups(t, db, map[string]string{
		"1.0.0.0":              "AU",
		"1.0.2.3":              "CN",
		"8.8.8.8":              "US",
		"::ffff:1.0.0.1":       "AU",
		"2001:200::1":          "JP",
		"2001:4860:4860::8888": "US",
		"1.0.4.0":              "",
		"9.9.9.9":              "",
		"2001:300::":           "",
	})
}

func TestDBLookupCIDR(t *testing.T) {
	data := "network,country\n" +
		"1.0.0.0/24,AU\n" +
		"1.0.1.0/24,CN\n" +
		"1.0.2.0/23,CN\n" +
		"8.8.8.0/24,US\n" +
		"2001:200::/32,JP\n"
	path := filepath.Join(t.TempDir(), "db.csv")
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	type record struct {
		Country string
	}
	db, err := NewDB[record](path, ',', CIDR, 0)
	if err != nil {
		t.Fatal(err)
	}
	testLookups(t, db, map[string]string{
		"1.0.0.1":     "AU",
		"1.0.3.255":   "CN",
		"8.8.8.8":     "US",
		"2001:200::1": "JP",
		"1.0.4.0":     "",
		"0.0.0.1":     "",
		"2001:201::":  "",
	})
}

func testLookups[T interface{ ~struct{ Country string } }](t *testing.T, db *DB[T], want map[string]string) {
	t.Helper()
	for ip, country := range want {
		r, err := db.Lookup(netip.MustParseAddr(ip))
		if country == "" {
			if err == nil {
				t.Errorf("Lookup(%s) = %+v; want not found", ip, *r)
			}
			continue
		}
		if err != nil {
			t.Errorf("Lookup(%s): %v", ip, err)
			continue
		}
		if got := struct{ Country string }(*r).Country; got != country {
			t.Errorf("Lookup(%s) = %q; want %q", ip, got, country)
		}
	}
}
