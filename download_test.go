package iplocation

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadOrCacheGzip(t *testing.T) {
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	_, _ = w.Write([]byte("1,2,US\n"))
	_ = w.Close()

	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path != "/db.csv.gz" {
			rw.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = rw.Write(gz.Bytes())
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL + "/db.csv.gz")
	if err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()

	// Downloading twice must request the same remote path: the URL must not
	// be modified by the first download.
	for i := 0; i < 2; i++ {
		file, _, err := downloadOrCache(cache, u, true)
		if err != nil {
			t.Fatalf("download %d: %v", i, err)
		}
		if filepath.Base(file) != "db.csv" {
			t.Errorf("cache file = %q; want db.csv", file)
		}
		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "1,2,US\n" {
			t.Errorf("content = %q", got)
		}
		if _, err := os.Stat(file + ".tmp"); !os.IsNotExist(err) {
			t.Errorf("temporary file left behind: %v", err)
		}
	}
	if u.Path != "/db.csv.gz" {
		t.Errorf("url path was modified to %q", u.Path)
	}
	for _, p := range paths {
		if p != "/db.csv.gz" {
			t.Errorf("unexpected request path %q", p)
		}
	}
}

func TestDownloadOrCacheError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL + "/missing.csv")
	cache := t.TempDir()
	if _, _, err := downloadOrCache(cache, u, false); err == nil {
		t.Fatal("expected error")
	}
	file, _ := cacheFile(cache, u)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("cache file should not exist: %v", err)
	}
}
