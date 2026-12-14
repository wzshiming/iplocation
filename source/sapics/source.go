package sapics

import (
	"fmt"
	"time"

	"github.com/wzshiming/iplocation"
)

// Update intervals follow the upstream release schedule.
const (
	daily       = 24 * time.Hour
	twiceWeekly = 3 * 24 * time.Hour
	monthly     = 15 * 24 * time.Hour
)

var (
	OriginASNIPv4   = NewDB[ASN](sourceURL("origin-asn", "ipv4"), 8, daily)
	OriginASNIPv6   = NewDB[ASN](sourceURL("origin-asn", "ipv6"), 8, daily)
	IptoasnASNIPv4  = NewDB[ASN](sourceURL("iptoasn-asn", "ipv4"), 8, daily)
	IptoasnASNIPv6  = NewDB[ASN](sourceURL("iptoasn-asn", "ipv6"), 8, daily)
	DbipASNIPv4     = NewDB[ASN](sourceURL("dbip-asn", "ipv4"), 8, monthly)
	DbipASNIPv6     = NewDB[ASN](sourceURL("dbip-asn", "ipv6"), 8, monthly)
	GeoLite2ASNIPv4 = NewDB[ASN](sourceURL("geolite2-asn", "ipv4"), 8, twiceWeekly)
	GeoLite2ASNIPv6 = NewDB[ASN](sourceURL("geolite2-asn", "ipv6"), 8, twiceWeekly)

	UserCountryIPv4     = NewDB[Country](sourceURL("user-country", "ipv4"), 8, daily)
	UserCountryIPv6     = NewDB[Country](sourceURL("user-country", "ipv6"), 8, daily)
	ServerCountryIPv4   = NewDB[Country](sourceURL("server-country", "ipv4"), 8, daily)
	ServerCountryIPv6   = NewDB[Country](sourceURL("server-country", "ipv6"), 8, daily)
	IptoasnCountryIPv4  = NewDB[Country](sourceURL("iptoasn-country", "ipv4"), 8, daily)
	IptoasnCountryIPv6  = NewDB[Country](sourceURL("iptoasn-country", "ipv6"), 8, daily)
	DbipCountryIPv4     = NewDB[Country](sourceURL("dbip-country", "ipv4"), 8, monthly)
	DbipCountryIPv6     = NewDB[Country](sourceURL("dbip-country", "ipv6"), 8, monthly)
	GeoLite2CountryIPv4 = NewDB[Country](sourceURL("geolite2-country", "ipv4"), 8, twiceWeekly)
	GeoLite2CountryIPv6 = NewDB[Country](sourceURL("geolite2-country", "ipv6"), 8, twiceWeekly)

	DbipCityIPv4     = NewDB[City](sourceURL("dbip-city", "ipv4"), 12, monthly)
	DbipCityIPv6     = NewDB[City](sourceURL("dbip-city", "ipv6"), 12, monthly)
	GeoLite2CityIPv4 = NewDB[City](sourceURL("geolite2-city", "ipv4"), 12, twiceWeekly)
	GeoLite2CityIPv6 = NewDB[City](sourceURL("geolite2-city", "ipv6"), 12, twiceWeekly)
)

// Upstream no longer publishes the databases below. They now point to the
// closest database that replaced them.
var (
	// Deprecated: use OriginASNIPv4.
	RouteViewsAsnDbipASNIPv4 = OriginASNIPv4
	// Deprecated: use OriginASNIPv6.
	RouteViewsAsnDbipASNIPv6 = OriginASNIPv6

	// Deprecated: use ServerCountryIPv4.
	AsnCountryIPv4 = ServerCountryIPv4
	// Deprecated: use ServerCountryIPv6.
	AsnCountryIPv6 = ServerCountryIPv6
	// Deprecated: use ServerCountryIPv4.
	GeoAsnCountryIPv4 = ServerCountryIPv4
	// Deprecated: use ServerCountryIPv6.
	GeoAsnCountryIPv6 = ServerCountryIPv6
	// Deprecated: use ServerCountryIPv4.
	GeoWhoisAsnCountryIPv4 = ServerCountryIPv4
	// Deprecated: use ServerCountryIPv6.
	GeoWhoisAsnCountryIPv6 = ServerCountryIPv6
)

func NewDB[T any](dbPath string, cacheLevel int, updateInterval time.Duration) *iplocation.LazyDB[T] {
	return iplocation.MustLazyDB[T](dbPath, ',', iplocation.DecRange, cacheLevel, updateInterval)
}

const baseURL = "https://github.com/sapics/ip-location-db/releases/download/latest"

// sourceURL build the url of db file
// https://github.com/sapics/ip-location-db
//
// Since June 18, 2026 the files are distributed as GitHub release assets
// instead of files in the repository.
func sourceURL(source string, v string) string {
	var ext = "csv"

	switch source {
	case "dbip-city", "geolite2-city":
		ext = "csv.gz"
	}

	return fmt.Sprintf("%s/%s-%s-num.%s", baseURL, source, v, ext)
}
