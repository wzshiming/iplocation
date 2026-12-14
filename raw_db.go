package iplocation

import (
	"bytes"
	"errors"
	"fmt"
	"net/netip"

	"github.com/wzshiming/bsbf"
)

var ErrNotFound = errors.New("not found")

type RawDB struct {
	db      *bsbf.BSBF
	ipToKey func(addr netip.Addr) ([]byte, error)
}

type RangeKind uint

const (
	_ RangeKind = iota
	// CIDR is a line starting with a prefix, e.g. "1.0.0.0/24,AU".
	// Prefixes must be sorted and must not overlap.
	CIDR
	// RawRange is a line starting with two IP addresses,
	// e.g. "1.0.0.0,1.0.0.255,AU" or "2001:200::,2001:200:ffff::,JP".
	RawRange

	// DecRange is a line starting with two decimal numbers,
	// e.g. "16777216,16777471,AU".
	DecRange
	// HexRange is a line starting with two hexadecimal numbers,
	// e.g. "1000000,10000ff,AU".
	HexRange
)

func NewRawDB(path string, sep byte, rangeKind RangeKind, cacheLevel int) (*RawDB, error) {
	var (
		ipToKey func(addr netip.Addr) ([]byte, error)
		keySep  func(a []byte) ([]byte, []byte)
		cmp     func(a, b []byte) int
	)
	switch rangeKind {
	default:
		return nil, fmt.Errorf("unknown IP range kind %d", rangeKind)
	case DecRange:
		ipToKey = ip2NumberDec
		keySep = keySepAfter2(sep)
		cmp = cmpInBetween(sep)
	case HexRange:
		ipToKey = ip2NumberHex
		keySep = keySepAfter2(sep)
		cmp = cmpInBetween(sep)
	case RawRange:
		ipToKey = ip2Raw
		keySep = keySepAfter2(sep)
		cmp = cmpAddrInBetween(sep)
	case CIDR:
		ipToKey = ip2Raw
		keySep = keySepAfter1(sep)
		cmp = cmpAddrInPrefix
	}
	bs := bsbf.NewBSBF(
		bsbf.WithPath(path),
		bsbf.WithKeySepFunc(keySep),
		bsbf.WithCmpFunc(cmp),
		bsbf.WithCacheLevel(cacheLevel),
	)
	d := &RawDB{
		db:      bs,
		ipToKey: ipToKey,
	}
	return d, nil
}

func (d *RawDB) Lookup(addr netip.Addr) ([]byte, error) {
	ip, err := d.ipToKey(addr)
	if err != nil {
		return nil, err
	}

	iter, ok, err := d.db.Search(ip)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: ip %s", ErrNotFound, addr)
	}
	// The value points into the file mapping, which is released when the
	// database is closed: hand out a copy so it stays valid.
	return bytes.Clone(iter.Value()), nil
}

// Reload maps the file again, e.g. after it was changed.
func (d *RawDB) Reload() error {
	return d.Close()
}

// Close releases the file mapping. A later Lookup maps the file again,
// so Close may also be used to pick up a file that was replaced.
// It must not run concurrently with Lookup.
func (d *RawDB) Close() error {
	return d.db.Close()
}
