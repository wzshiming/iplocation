package iplocation

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type lazyRecord struct {
	Country string
}

// waitUpdated triggers a background update and waits for it to finish.
func waitUpdated[T any](t *testing.T, d *LazyDB[T]) {
	t.Helper()
	d.mut.Lock()
	d.updated = time.Time{}
	d.nextRetry = time.Time{}
	d.mut.Unlock()
	if err := d.init(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1000; i++ {
		d.mut.Lock()
		updating := d.updating
		d.mut.Unlock()
		if !updating {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("update did not finish")
}

func TestLazyDBRemoteUpdate(t *testing.T) {
	var (
		mut      sync.Mutex
		body     = "1.0.0.0,1.0.0.255,AU\n"
		etag     = `"v1"`
		requests atomic.Int32
		notMod   atomic.Int32
	)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		mut.Lock()
		defer mut.Unlock()
		if r.Header.Get("If-None-Match") == etag {
			notMod.Add(1)
			rw.WriteHeader(http.StatusNotModified)
			return
		}
		rw.Header().Set("ETag", etag)
		_, _ = rw.Write([]byte(body))
	}))
	defer srv.Close()

	d, err := NewLazyDB[lazyRecord](srv.URL+"/db.csv", ',', RawRange, 4, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	d.cachePath = t.TempDir()

	addr := netip.MustParseAddr("1.0.0.1")
	lookup := func(want string) {
		t.Helper()
		r, err := d.Lookup(addr)
		if err != nil {
			t.Fatal(err)
		}
		if r.Country != want {
			t.Errorf("country = %q; want %q", r.Country, want)
		}
	}
	lookup("AU")
	kept, err := d.Lookup(addr)
	if err != nil {
		t.Fatal(err)
	}

	// Unchanged upstream: answered with 304.
	waitUpdated(t, d)
	if notMod.Load() != 1 {
		t.Errorf("conditional requests = %d; want 1", notMod.Load())
	}
	lookup("AU")

	// Changed upstream: the new file replaces the old one.
	mut.Lock()
	body, etag = "1.0.0.0,1.0.0.255,CN\n", `"v2"`
	mut.Unlock()
	waitUpdated(t, d)
	lookup("CN")

	// A result from before the update stays valid after its mapping
	// was released.
	if kept.Country != "AU" {
		t.Errorf("kept result changed to %+v", kept)
	}
	if n := requests.Load(); n != 3 {
		t.Errorf("requests = %d; want 3", n)
	}
}

func TestLazyDBConcurrentUpdate(t *testing.T) {
	var flip atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if flip.Load() {
			_, _ = rw.Write([]byte("1.0.0.0,1.0.0.255,AU\n"))
		} else {
			_, _ = rw.Write([]byte("1.0.0.0,1.0.0.255,CN\n"))
		}
	}))
	defer srv.Close()

	d, err := NewLazyDB[lazyRecord](srv.URL+"/db.csv", ',', RawRange, 4, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	d.cachePath = t.TempDir()
	addr := netip.MustParseAddr("1.0.0.1")
	if _, err := d.Lookup(addr); err != nil {
		t.Fatal(err)
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				r, err := d.Lookup(addr)
				if err != nil {
					t.Error(err)
					return
				}
				if r.Country != "AU" && r.Country != "CN" {
					t.Errorf("unexpected %+v", r)
					return
				}
			}
		}()
	}
	for i := 0; i < 20; i++ {
		flip.Store(i%2 == 0)
		waitUpdated(t, d)
	}
	close(stop)
	wg.Wait()
}

func TestLazyDBFirstDownloadBackoff(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		rw.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	d, err := NewLazyDB[lazyRecord](srv.URL+"/db.csv", ',', RawRange, 4, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	d.cachePath = t.TempDir()
	for i := 0; i < 5; i++ {
		if _, err := d.Lookup(netip.MustParseAddr("1.0.0.1")); err == nil {
			t.Fatal("expected error")
		}
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("requests = %d; want 1", n)
	}
}

type testCountry struct {
	CountryCode string `json:"countryCode"`
}

func TestLazyDBWithCachePath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		// 1.1.1.0 - 1.1.1.255
		_, _ = rw.Write([]byte("16843008,16843263,AU\n"))
	}))
	defer srv.Close()

	base, err := NewLazyDB[testCountry](srv.URL+"/country.csv", ',', DecRange, 8, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if dir, _ := base.CachePath(); !strings.HasSuffix(dir, ".iplocation") {
		t.Fatalf("default cache path = %q", dir)
	}

	cache := t.TempDir()
	db, err := base.With(WithCachePath(cache), WithUpdateInterval(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if dir, _ := db.CachePath(); dir != cache || db.UpdateInterval() != time.Hour {
		t.Fatalf("With: cache path %q, interval %v", dir, db.UpdateInterval())
	}
	if dir, _ := base.CachePath(); dir == cache || base.UpdateInterval() != 24*time.Hour {
		t.Fatal("With changed the receiver")
	}
	// A zero interval keeps the current one.
	if kept, _ := db.With(WithUpdateInterval(0)); kept.UpdateInterval() != time.Hour {
		t.Fatalf("WithUpdateInterval(0): interval %v", kept.UpdateInterval())
	}

	got, err := db.Lookup(netip.MustParseAddr("1.1.1.1"))
	if err != nil {
		t.Fatal(err)
	}
	if got.CountryCode != "AU" {
		t.Fatalf("country = %q; want AU", got.CountryCode)
	}
	host := strings.TrimPrefix(srv.URL, "http://")
	if _, err := os.Stat(filepath.Join(cache, host, "country.csv")); err != nil {
		t.Fatalf("not cached under the cache path: %v", err)
	}
}
