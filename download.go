package iplocation

import (
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wzshiming/httpseek"
)

// Transform rewrites a downloaded database before it is cached,
// e.g. to convert it into a format that can be binary searched.
type Transform func(r io.Reader, w io.Writer) error

type compression int

const (
	compressionNone compression = iota
	compressionGzip
	compressionZip
)

// httpClient downloads databases. Some are hundreds of megabytes, so the
// whole transfer may take a while, but a server that stops answering must
// not hang an update forever.
//
// A transfer cut off midway is resumed with a Range request from where it
// stopped instead of starting over; If-Range with the response's ETag or
// Last-Modified makes sure a file that changed in between is not spliced
// with its old content.
var httpClient = newHTTPClient(baseTransport)

// newHTTPClient downloads databases over rt, resuming cut-off transfers.
func newHTTPClient(rt http.RoundTripper) *http.Client {
	return &http.Client{
		Timeout:   30 * time.Minute,
		Transport: httpseek.NewMustReaderTransport(rt, httpseek.RetryWithBackoff(5, time.Second)),
	}
}

var baseTransport = &http.Transport{
	Proxy: http.ProxyFromEnvironment,
	DialContext: (&net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext,
	ForceAttemptHTTP2:     true,
	MaxIdleConns:          10,
	IdleConnTimeout:       90 * time.Second,
	TLSHandshakeTimeout:   10 * time.Second,
	ResponseHeaderTimeout: time.Minute,
	ExpectContinueTimeout: time.Second,
}

// cacheFile returns the local path a remote file is cached at.
// A ".gz" or ".zip" suffix is dropped because the file is stored decompressed.
func cacheFile(cachePath string, u *url.URL) (string, compression) {
	p := u.Path
	c := compressionNone
	switch {
	case strings.HasSuffix(p, ".gz"):
		c = compressionGzip
		p = strings.TrimSuffix(p, ".gz")
	case strings.HasSuffix(p, ".zip"):
		c = compressionZip
		p = strings.TrimSuffix(p, ".zip")
	}
	return filepath.Join(cachePath, u.Host, filepath.FromSlash(p)), c
}

// cacheMeta holds the validators of a cached file, sent back to the server
// so that an unchanged database is not downloaded again.
type cacheMeta struct {
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"lastModified,omitempty"`
}

func metaFile(file string) string {
	return file + ".meta.json"
}

func readMeta(file string) cacheMeta {
	var m cacheMeta
	data, err := os.ReadFile(metaFile(file))
	if err == nil {
		_ = json.Unmarshal(data, &m)
	}
	return m
}

func writeMeta(file string, m cacheMeta) error {
	if m == (cacheMeta{}) {
		err := os.Remove(metaFile(file))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return os.WriteFile(metaFile(file), data, 0600)
}

// fetched is a downloaded file that has not been installed in the cache yet.
type fetched struct {
	file string // where the file is cached
	tmp  string // where the file was downloaded
	meta cacheMeta
}

// install moves the downloaded file to its place in the cache.
func (f *fetched) install() error {
	err := os.Rename(f.tmp, f.file)
	if err != nil {
		_ = os.Remove(f.tmp)
		return err
	}
	// The validators only save bandwidth: an error here is not worth
	// failing the update for.
	_ = writeMeta(f.file, f.meta)
	return nil
}

// discard removes the downloaded file.
func (f *fetched) discard() {
	_ = os.Remove(f.tmp)
}

// fetch downloads u into a temporary file next to its cache file.
// If conditional is true and the server reports that the cached file is
// still current, fetch returns nil and touches the cached file.
func fetch(ctx context.Context, client *http.Client, cachePath string, u *url.URL, conditional bool, transform Transform) (*fetched, error) {
	file, comp := cacheFile(cachePath, u)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "wzshiming/iplocation")
	if conditional {
		m := readMeta(file)
		if m.ETag != "" {
			req.Header.Set("If-None-Match", m.ETag)
		}
		if m.LastModified != "" {
			req.Header.Set("If-Modified-Since", m.LastModified)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotModified:
		if conditional {
			now := time.Now()
			err = os.Chtimes(file, now, now)
			if err == nil {
				return nil, nil
			}
			// The cached file is gone: download it again.
			return fetch(ctx, client, cachePath, u, false, transform)
		}
		fallthrough
	default:
		return nil, fmt.Errorf("unexpected status code %d for %s", resp.StatusCode, u)
	}

	err = os.MkdirAll(filepath.Dir(file), 0700)
	if err != nil {
		return nil, err
	}

	tmp := file + ".tmp"
	err = writeBody(file, tmp, resp.Body, comp, transform)
	if err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return &fetched{
		file: file,
		tmp:  tmp,
		meta: cacheMeta{
			ETag:         resp.Header.Get("ETag"),
			LastModified: resp.Header.Get("Last-Modified"),
		},
	}, nil
}

// downloadOrCache returns the cached copy of u, downloading it if it is not
// cached yet or if force is true.
func downloadOrCache(client *http.Client, cachePath string, u *url.URL, force bool, transform Transform) (string, time.Time, error) {
	file, _ := cacheFile(cachePath, u)

	if !force {
		fi, err := os.Stat(file)
		if err == nil && fi.Size() != 0 {
			return file, fi.ModTime(), nil
		}
	}

	f, err := fetch(context.Background(), client, cachePath, u, false, transform)
	if err != nil {
		return "", time.Time{}, err
	}
	err = f.install()
	if err != nil {
		return "", time.Time{}, err
	}
	return file, time.Now(), nil
}

// writeBody decompresses and transforms body into the file tmp.
// The file is closed before returning so it can be renamed on every platform.
func writeBody(file, tmp string, body io.Reader, comp compression, transform Transform) error {
	switch comp {
	case compressionGzip:
		r, err := gzip.NewReader(body)
		if err != nil {
			return err
		}
		defer r.Close()
		body = r
	case compressionZip:
		// A zip archive needs random access, so save it first.
		archive := file + ".zip.tmp"
		err := writeFile(archive, body, nil)
		if err != nil {
			_ = os.Remove(archive)
			return err
		}
		defer os.Remove(archive)

		zr, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer zr.Close()

		r, err := openSingleFile(&zr.Reader)
		if err != nil {
			return err
		}
		defer r.Close()
		body = r
	}
	return writeFile(tmp, body, transform)
}

// openSingleFile opens the only regular file of a zip archive.
func openSingleFile(zr *zip.Reader) (io.ReadCloser, error) {
	var found *zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if found != nil {
			return nil, errors.New("zip archive contains more than one file")
		}
		found = f
	}
	if found == nil {
		return nil, errors.New("zip archive contains no file")
	}
	return found.Open()
}

func writeFile(file string, r io.Reader, transform Transform) error {
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}

	if transform == nil {
		_, err = io.Copy(f, r)
	} else {
		w := bufio.NewWriter(f)
		err = transform(r, w)
		if err == nil {
			err = w.Flush()
		}
	}
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
