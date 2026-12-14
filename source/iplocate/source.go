package iplocate

import (
	"fmt"
	"time"

	"github.com/wzshiming/iplocation"
)

// The databases are updated daily upstream.
const updateInterval = 24 * time.Hour

// Each database holds both IPv4 and IPv6 ranges.
var (
	CountryDB = NewDB[Country](sourceURL("ip-to-country"), 12, updateInterval)
	ASNDB     = NewDB[ASN](sourceURL("ip-to-asn"), 12, updateInterval)
)

// NewDB downloads a CIDR database and flattens its nested prefixes into
// sorted ranges, so that it can be binary searched.
func NewDB[T any](dbPath string, cacheLevel int, updateInterval time.Duration) *iplocation.LazyDB[T] {
	return iplocation.MustLazyDB[T](dbPath, '\t', iplocation.RawRange, cacheLevel, updateInterval,
		iplocation.WithTransform(iplocation.CIDRCSVToRawRange),
	)
}

// sourceURL build the url of db file
// https://github.com/iplocate/ip-address-databases
//
// The files are stored with Git LFS, so they are served from
// media.githubusercontent.com instead of raw.githubusercontent.com.
func sourceURL(name string) string {
	return fmt.Sprintf("https://media.githubusercontent.com/media/iplocate/ip-address-databases/main/%s/%s.csv.zip",
		name, name,
	)
}
