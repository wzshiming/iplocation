package iplocation

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

// cacheFile returns the local path a remote file is cached at.
// A ".gz" suffix is dropped because the file is stored decompressed.
func cacheFile(cachePath string, u *url.URL) (file string, isGzip bool) {
	p := u.Path
	if strings.HasSuffix(p, ".gz") {
		isGzip = true
		p = strings.TrimSuffix(p, ".gz")
	}
	return path.Join(cachePath, u.Host, p), isGzip
}

func downloadOrCache(cachePath string, u *url.URL, force bool) (string, time.Time, error) {
	file, isGzip := cacheFile(cachePath, u)

	if !force {
		fi, err := os.Stat(file)
		if err == nil && fi.Size() != 0 {
			return file, fi.ModTime(), nil
		}
	}

	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set("User-Agent", "wzshiming/iplocation")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", time.Time{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", time.Time{}, fmt.Errorf("unexpected status code %d for %s", resp.StatusCode, u)
	}

	err = os.MkdirAll(path.Dir(file), 0700)
	if err != nil {
		return "", time.Time{}, err
	}

	tmp := file + ".tmp"
	err = writeBody(tmp, resp.Body, isGzip)
	if err != nil {
		_ = os.Remove(tmp)
		return "", time.Time{}, err
	}

	err = os.Rename(tmp, file)
	if err != nil {
		_ = os.Remove(tmp)
		return "", time.Time{}, err
	}
	return file, time.Now(), nil
}

// writeBody writes body to file, decompressing it first if isGzip is set.
// The file is closed before returning so it can be renamed on every platform.
func writeBody(file string, body io.Reader, isGzip bool) error {
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}

	if isGzip {
		r, err := gzip.NewReader(body)
		if err != nil {
			_ = f.Close()
			return err
		}
		defer r.Close()
		body = r
	}

	_, err = io.Copy(f, body)
	if err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
