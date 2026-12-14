package source

import (
	"errors"
	"testing"
	"time"

	"github.com/wzshiming/iplocation"
	"github.com/wzshiming/iplocation/source/iplocate"
	"github.com/wzshiming/iplocation/source/sapics"
)

func TestNew(t *testing.T) {
	cache := t.TempDir()
	opts := []iplocation.LazyDBOption{iplocation.WithCachePath(cache), iplocation.WithUpdateInterval(time.Hour)}
	for name := range Sources {
		src, err := New(name, opts...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if src == Sources[name] {
			t.Fatalf("%s: New returned the shared source", name)
		}
	}

	src, _ := New("sapics-geolite2-country", opts...)
	w := src.(*sourceWrapper[sapics.Country])
	for _, db := range []*iplocation.LazyDB[sapics.Country]{w.ipv4, w.ipv6} {
		if dir, _ := db.CachePath(); dir != cache || db.UpdateInterval() != time.Hour {
			t.Fatalf("cache path %q, interval %v", dir, db.UpdateInterval())
		}
	}
	if dir, _ := sapics.GeoLite2CountryIPv4.CachePath(); w.ipv4 == sapics.GeoLite2CountryIPv4 || dir == cache {
		t.Fatal("New changed the shared database")
	}

	// A database holding both families stays a single database.
	src, _ = New("iplocate-free-country", opts...)
	both := src.(*sourceWrapper[iplocate.Country])
	if both.ipv4 != both.ipv6 {
		t.Fatal("iplocate database was copied twice")
	}

	if _, err := New("nope"); !errors.Is(err, ErrUnknownSource) {
		t.Fatalf("err = %v; want ErrUnknownSource", err)
	}
}
