package source

import (
	"errors"
	"fmt"
	"net/netip"

	"github.com/wzshiming/iplocation"
	"github.com/wzshiming/iplocation/source/iplocate"
	"github.com/wzshiming/iplocation/source/iptoasn"
	"github.com/wzshiming/iplocation/source/sapics"
	"github.com/wzshiming/iplocation/source/tdulcet"
)

type Source interface {
	Lookup(addr netip.Addr) (any, error)
}

// ErrUnknownSource is returned by New for a name that is not in Sources.
var ErrUnknownSource = errors.New("unknown source")

// New returns a fresh copy of the named source with opts applied, e.g.
// WithCachePath or WithUpdateInterval. Unlike the shared values in Sources,
// it has its own cache and download state.
func New(name string, opts ...iplocation.LazyDBOption) (Source, error) {
	src, ok := Sources[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownSource, name)
	}
	return src.(interface {
		with(opts []iplocation.LazyDBOption) (Source, error)
	}).with(opts)
}

type sourceWrapper[T any] struct {
	ipv4 *iplocation.LazyDB[T]
	ipv6 *iplocation.LazyDB[T]
}

func newSourceWrapper[T any](ipv4, ipv6 *iplocation.LazyDB[T]) Source {
	return &sourceWrapper[T]{
		ipv4: ipv4,
		ipv6: ipv6,
	}
}

func (s sourceWrapper[T]) with(opts []iplocation.LazyDBOption) (Source, error) {
	ipv4, err := s.ipv4.With(opts...)
	if err != nil {
		return nil, err
	}
	// Some databases hold both families in one file.
	ipv6 := ipv4
	if s.ipv6 != s.ipv4 {
		ipv6, err = s.ipv6.With(opts...)
		if err != nil {
			return nil, err
		}
	}
	return newSourceWrapper(ipv4, ipv6), nil
}

func (s sourceWrapper[T]) Lookup(addr netip.Addr) (any, error) {
	// IPv4-mapped IPv6 addresses (::ffff:a.b.c.d) are only in the IPv4 databases.
	addr = addr.Unmap()
	if addr.Is4() {
		return s.ipv4.Lookup(addr)
	}
	return s.ipv6.Lookup(addr)
}

var (
	sapicsOriginASN     = newSourceWrapper(sapics.OriginASNIPv4, sapics.OriginASNIPv6)
	sapicsServerCountry = newSourceWrapper(sapics.ServerCountryIPv4, sapics.ServerCountryIPv6)
	tdulcetGeoWhoisAsn  = newSourceWrapper(tdulcet.GeoWhoisAsnCountryIPv4, tdulcet.GeoWhoisAsnCountryIPv6)

	tdulcetGeolite2CityEN = newSourceWrapper(tdulcet.Geolite2CityIPv4, tdulcet.Geolite2CityIPv6)

	// The ip2asn rows carry both the AS and its country.
	iptoasnIP2ASN = newSourceWrapper(iptoasn.ASNIPv4, iptoasn.ASNIPv6)
)

var Sources = map[string]Source{
	"tdulcet-geowhoisasn-country": tdulcetGeoWhoisAsn,
	"tdulcet-server-country":      tdulcetGeoWhoisAsn,
	"tdulcet-iptoasn-country":     newSourceWrapper(tdulcet.IptoasnCountryIPv4, tdulcet.IptoasnCountryIPv6),
	"tdulcet-ipinfo-country":      newSourceWrapper(tdulcet.IpinfoCountryIPv4, tdulcet.IpinfoCountryIPv6),

	"tdulcet-dbip-country": newSourceWrapper(tdulcet.DbipCountryIPv4, tdulcet.DbipCountryIPv6),
	"tdulcet-dbip-city":    newSourceWrapper(tdulcet.DbipCityIPv4, tdulcet.DbipCityIPv6),

	"tdulcet-ip2location-country": newSourceWrapper(tdulcet.Ip2locationCountryIPv4, tdulcet.Ip2locationCountryIPv6),
	"tdulcet-ip2location-city":    newSourceWrapper(tdulcet.Ip2locationCityIPv4, tdulcet.Ip2locationCityIPv6),

	"tdulcet-geolite2-country": newSourceWrapper(tdulcet.Geolite2CountryIPv4, tdulcet.Geolite2CountryIPv6),
	"tdulcet-geolite2-city":    tdulcetGeolite2CityEN,

	// Localized GeoLite2 city names.
	"tdulcet-geolite2-en-city":    tdulcetGeolite2CityEN,
	"tdulcet-geolite2-de-city":    newSourceWrapper(tdulcet.Geolite2CityIPv4DE, tdulcet.Geolite2CityIPv6DE),
	"tdulcet-geolite2-es-city":    newSourceWrapper(tdulcet.Geolite2CityIPv4ES, tdulcet.Geolite2CityIPv6ES),
	"tdulcet-geolite2-fr-city":    newSourceWrapper(tdulcet.Geolite2CityIPv4FR, tdulcet.Geolite2CityIPv6FR),
	"tdulcet-geolite2-ja-city":    newSourceWrapper(tdulcet.Geolite2CityIPv4JA, tdulcet.Geolite2CityIPv6JA),
	"tdulcet-geolite2-pt-br-city": newSourceWrapper(tdulcet.Geolite2CityIPv4PTBR, tdulcet.Geolite2CityIPv6PTBR),
	"tdulcet-geolite2-ru-city":    newSourceWrapper(tdulcet.Geolite2CityIPv4RU, tdulcet.Geolite2CityIPv6RU),
	"tdulcet-geolite2-zh-cn-city": newSourceWrapper(tdulcet.Geolite2CityIPv4ZHCN, tdulcet.Geolite2CityIPv6ZHCN),

	"sapics-origin-asn":     sapicsOriginASN,
	"sapics-user-country":   newSourceWrapper(sapics.UserCountryIPv4, sapics.UserCountryIPv6),
	"sapics-server-country": sapicsServerCountry,

	"sapics-iptoasn-asn":     newSourceWrapper(sapics.IptoasnASNIPv4, sapics.IptoasnASNIPv6),
	"sapics-iptoasn-country": newSourceWrapper(sapics.IptoasnCountryIPv4, sapics.IptoasnCountryIPv6),

	"sapics-geolite2-asn":     newSourceWrapper(sapics.GeoLite2ASNIPv4, sapics.GeoLite2ASNIPv6),
	"sapics-geolite2-country": newSourceWrapper(sapics.GeoLite2CountryIPv4, sapics.GeoLite2CountryIPv6),
	"sapics-geolite2-city":    newSourceWrapper(sapics.GeoLite2CityIPv4, sapics.GeoLite2CityIPv6),

	"sapics-dbip-asn":     newSourceWrapper(sapics.DbipASNIPv4, sapics.DbipASNIPv6),
	"sapics-dbip-country": newSourceWrapper(sapics.DbipCountryIPv4, sapics.DbipCountryIPv6),
	"sapics-dbip-city":    newSourceWrapper(sapics.DbipCityIPv4, sapics.DbipCityIPv6),

	"iptoasn-ip2asn-asn":     iptoasnIP2ASN,
	"iptoasn-ip2asn-country": iptoasnIP2ASN,

	"iplocate-free-asn":     newSourceWrapper(iplocate.ASNDB, iplocate.ASNDB),
	"iplocate-free-country": newSourceWrapper(iplocate.CountryDB, iplocate.CountryDB),

	// Deprecated: upstream no longer publishes these databases,
	// they are kept as aliases of their replacements.
	"sapics-routeviewsasndbip-asn": sapicsOriginASN,
	"sapics-asn-country":           sapicsServerCountry,
	"sapics-geoasn-country":        sapicsServerCountry,
	"sapics-geowhoisasn-country":   sapicsServerCountry,
}
