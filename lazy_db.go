package iplocation

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"sync"
	"time"
)

// LazyDB is a database that is opened on first use and kept up to date.
// A remote database is downloaded into the cache directory (see CacheDir)
// and refreshed in the background; a local file is reloaded when it changes.
type LazyDB[T any] struct {
	dbPath *url.URL

	sep        byte
	rangeKind  RangeKind
	cacheLevel int
	// transform rewrites remote files after download.
	transform Transform

	updatedInterval time.Duration

	// swap is held for reading by lookups and for writing while the
	// database file is replaced, so no lookup reads a released mapping.
	swap sync.RWMutex

	// mut guards the fields below.
	mut       sync.Mutex
	db        *DB[T]
	cachePath string
	updating  bool
	updated   time.Time
	// nextRetry delays the next remote update after a failed attempt,
	// so an unreachable source is not downloaded again on every lookup.
	nextRetry time.Time
	// lastErr is the error of the failed first download, returned until
	// nextRetry.
	lastErr error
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

	return &LazyDB[T]{
		dbPath:          u,
		sep:             sep,
		rangeKind:       rangeKind,
		cacheLevel:      cacheLevel,
		updatedInterval: updateInterval,
		transform:       o.transform,
	}, nil
}

// retryInterval is how long to wait after a failed remote update.
func (d *LazyDB[T]) retryInterval() time.Duration {
	return min(d.updatedInterval, time.Hour)
}

// firstRetryInterval is how long to wait after the first download failed.
// Lookups fail until it succeeds, so it is retried sooner.
func (d *LazyDB[T]) firstRetryInterval() time.Duration {
	return min(d.updatedInterval, time.Minute)
}

// replace closes the database while f is installed in its place;
// the next lookup maps the new file.
func (d *LazyDB[T]) replace(f *fetched) error {
	d.swap.Lock()
	defer d.swap.Unlock()
	// The mapping is released before the file is renamed: Windows
	// refuses to replace a mapped file.
	_ = d.db.Close()
	return f.install()
}

func (d *LazyDB[T]) updateFromRemote() {
	f, err := fetch(context.Background(), d.cachePath, d.dbPath, true, d.transform)
	if err == nil && f != nil {
		err = d.replace(f)
	}

	d.mut.Lock()
	defer d.mut.Unlock()
	if err == nil {
		d.updated = time.Now()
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

	if time.Now().Before(d.nextRetry) {
		if d.db == nil {
			return d.lastErr
		}
		return nil
	}

	switch d.dbPath.Scheme {
	case "http", "https":
		if d.db != nil {
			d.updating = true
			go d.updateFromRemote()
			return nil
		}

		if d.cachePath == "" {
			dir, err := CacheDir()
			if err != nil {
				return err
			}
			d.cachePath = dir
		}
		path, modTime, err := downloadOrCache(d.cachePath, d.dbPath, false, d.transform)
		if err != nil {
			d.lastErr = fmt.Errorf("unable to download %s file: %w", d.dbPath, err)
			d.nextRetry = time.Now().Add(d.firstRetryInterval())
			return d.lastErr
		}
		db, err := NewDB[T](path, d.sep, d.rangeKind, d.cacheLevel)
		if err != nil {
			return err
		}
		d.db = db
		d.updated = modTime
		d.lastErr = nil
	default:
		dbPath := d.dbPath.Path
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
				d.swap.Lock()
				err = d.db.Close()
				d.swap.Unlock()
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

	d.swap.RLock()
	defer d.swap.RUnlock()
	return d.db.Lookup(addr)
}
