package iplocation

import (
	"archive/zip"
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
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
	return path.Join(cachePath, u.Host, p), c
}

func downloadOrCache(cachePath string, u *url.URL, force bool, transform Transform) (string, time.Time, error) {
	file, comp := cacheFile(cachePath, u)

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
	err = writeBody(file, tmp, resp.Body, comp, transform)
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
	if err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
