package iptoasn

import (
	"fmt"
	"time"

	"github.com/wzshiming/iplocation"
)

// The database is rebuilt hourly upstream; checking twice a day is plenty
// for most uses and keeps the load on the upstream server low.
const updateInterval = 12 * time.Hour

var (
	ASNIPv4 = NewDB[ASN](sourceURL("v4"), 8, updateInterval)
	ASNIPv6 = NewDB[ASN](sourceURL("v6"), 8, updateInterval)
)

func NewDB[T any](dbPath string, cacheLevel int, updateInterval time.Duration) *iplocation.LazyDB[T] {
	return iplocation.MustLazyDB[T](dbPath, '\t', iplocation.RawRange, cacheLevel, updateInterval)
}

// sourceURL build the url of db file
// https://iptoasn.com/
func sourceURL(v string) string {
	return fmt.Sprintf("https://iptoasn.com/data/ip2asn-%s.tsv.gz", v)
}
