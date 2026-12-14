package iplocation

import (
	"net/netip"
)

type DB[T any] struct {
	db            *RawDB
	bytesToStruct func(b []byte, v *T) error
}

func NewDB[T any](dbPath string, sep byte, rangeKind RangeKind, cacheLevel int) (*DB[T], error) {
	toStruct, err := bytesToStruct[T](sep)
	if err != nil {
		return nil, err
	}
	rdb, err := NewRawDB(dbPath, sep, rangeKind, cacheLevel)
	if err != nil {
		return nil, err
	}
	return &DB[T]{
		db:            rdb,
		bytesToStruct: toStruct,
	}, nil
}

func (d *DB[T]) Lookup(addr netip.Addr) (*T, error) {
	data, err := d.db.Lookup(addr)
	if err != nil {
		return nil, err
	}

	var t T
	err = d.bytesToStruct(data, &t)
	if err != nil {
		return nil, err
	}

	return &t, nil
}

// Reload maps the file again, e.g. after it was changed.
func (d *DB[T]) Reload() error {
	return d.db.Reload()
}

// Close releases the file mapping. A later Lookup maps the file again.
// It must not run concurrently with Lookup.
func (d *DB[T]) Close() error {
	return d.db.Close()
}
