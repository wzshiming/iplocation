package iplocation

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path"
	"sync"
	"time"
)

type LazyDB[T any] struct {
	dbPath *url.URL

	sep        byte
	rangeKind  RangeKind
	cacheLevel int
	cachePath  string

	db              *DB[T]
	updating        bool
	updated         time.Time
	updatedInterval time.Duration
	// nextRetry delays the next remote update after a failed attempt,
	// so an unreachable source is not downloaded again on every lookup.
	nextRetry time.Time
	// transform rewrites remote files after download.
	transform Transform

	mut sync.Mutex
}

// LazyDBOption configures a LazyDB.
type LazyDBOption func(o *lazyDBOptions)

type lazyDBOptions struct {
	transform Transform
}

// WithTransform rewrites the remote file after it is downloaded and
// decompressed, before it is cached and searched. It is not applied to
// local files.
func WithTransform(t Transform) LazyDBOption {
	return func(o *lazyDBOptions) {
		o.transform = t
	}
}

func MustLazyDB[T any](dbPath string, sep byte, rangeKind RangeKind, cacheLevel int, updateInterval time.Duration, opts ...LazyDBOption) *LazyDB[T] {
	db, err := NewLazyDB[T](dbPath, sep, rangeKind, cacheLevel, updateInterval, opts...)
	if err != nil {
		panic(err)
	}
	return db
}

func NewLazyDB[T any](dbPath string, sep byte, rangeKind RangeKind, cacheLevel int, updateInterval time.Duration, opts ...LazyDBOption) (*LazyDB[T], error) {
	var o lazyDBOptions
	for _, opt := range opts {
		opt(&o)
	}

	u, err := url.Parse(dbPath)
	if err != nil {
		return nil, err
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	return &LazyDB[T]{
		dbPath:          u,
		sep:             sep,
		rangeKind:       rangeKind,
		cacheLevel:      cacheLevel,
		cachePath:       path.Join(homeDir, ".iplocation"),
		updatedInterval: updateInterval,
		transform:       o.transform,
	}, nil
}

// retryInterval is how long to wait after a failed remote update.
func (d *LazyDB[T]) retryInterval() time.Duration {
	return min(d.updatedInterval, time.Hour)
}

func (d *LazyDB[T]) updateFromRemote() {
	_, modTime, err := downloadOrCache(d.cachePath, d.dbPath, true, d.transform)
	d.mut.Lock()
	defer d.mut.Unlock()
	if err == nil {
		err = d.db.Reload()
	}
	if err == nil {
		d.updated = modTime
	} else {
		d.nextRetry = time.Now().Add(d.retryInterval())
	}
	d.updating = false
}

func (d *LazyDB[T]) init() error {
	d.mut.Lock()
	defer d.mut.Unlock()
	if d.updating {
		return nil
	}

	if !d.updated.IsZero() && time.Since(d.updated) < d.updatedInterval {
		return nil
	}

	if d.db != nil && time.Now().Before(d.nextRetry) {
		return nil
	}

	dbPath := d.dbPath.Path
	switch d.dbPath.Scheme {
	case "http", "https":
		if d.db == nil {
			path, modTime, err := downloadOrCache(d.cachePath, d.dbPath, false, d.transform)
			if err != nil {
				return fmt.Errorf("unable to download %s file: %w", d.dbPath, err)
			}
			db, err := NewDB[T](path, d.sep, d.rangeKind, d.cacheLevel)
			if err != nil {
				return err
			}
			d.db = db
			d.updated = modTime
		} else {

			d.updating = true
			go d.updateFromRemote()
		}
	default:
		if d.db == nil {
			db, err := NewDB[T](dbPath, d.sep, d.rangeKind, d.cacheLevel)
			if err != nil {
				return err
			}
			d.db = db
		}
		fi, err := os.Stat(dbPath)
		if err == nil {
			modTime := fi.ModTime()
			if d.updated.IsZero() {
				d.updated = modTime
			} else if d.updated.Before(modTime) {
				err = d.db.Reload()
				if err != nil {
					return err
				}
				d.updated = modTime
			}
		}
	}
	return nil
}

func (d *LazyDB[T]) Lookup(addr netip.Addr) (*T, error) {
	err := d.init()
	if err != nil {
		return nil, err
	}

	return d.db.Lookup(addr)
}
