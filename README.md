# iplocation

IP to ASN / country / city lookup backed by free, regularly updated databases.
Databases are downloaded on first use, cached in `~/.iplocation`, and refreshed
in the background following the upstream update schedule. Downloads honor
`HTTP_PROXY` and `HTTPS_PROXY`; a Go program can pass its own transport with
`iplocation.WithTransport`, for example to download through a proxy dialer.

## Usage

```bash
iplocation list
iplocation query --source sapics-user-country 8.8.8.8
iplocation server --addr :8080   # GET /api/ip/{ip}/{asn|country|city}?provider=sapics&source=geolite2
```

## Data sources

| Provider | Kind | Sources | Updated |
|---|---|---|---|
| [sapics/ip-location-db](https://github.com/sapics/ip-location-db) | asn | `origin-asn`, `iptoasn`, `geolite2`, `dbip` | daily / twice weekly / monthly |
| | country | `user-country`, `server-country`, `iptoasn`, `geolite2`, `dbip` | daily / twice weekly / monthly |
| | city | `geolite2`, `dbip` | twice weekly / monthly |
| [tdulcet/ip-geolocation-dbs](https://gitlab.com/tdulcet/ip-geolocation-dbs) | country | `server` (`geowhoisasn`), `iptoasn`, `ipinfo`, `geolite2`, `dbip`, `ip2location` | daily / weekly / monthly |
| | city | `geolite2`, `dbip`, `ip2location` | weekly / monthly |
| | city (localized) | `geolite2-{en,de,es,fr,ja,pt-br,ru,zh-cn}` | weekly |
| [iptoasn.com](https://iptoasn.com/) | asn, country | `ip2asn` | hourly (checked every 12h) |
| [IPLocate](https://github.com/iplocate/ip-address-databases) | asn, country | `free` | daily |

Source names are `{provider}-{source}-{kind}`, e.g. `sapics-geolite2-city`
or `tdulcet-geolite2-zh-cn-city` (server: `?provider=tdulcet&source=geolite2-zh-cn`).

Supported database formats: ranges as decimal or hexadecimal numbers,
ranges as IP addresses, and CIDR prefixes. Nested or unsorted CIDR prefixes
(as published by IPLocate) are flattened into sorted ranges after download.

The sapics `routeviewsasndbip-asn`, `asn-country`, `geoasn-country` and
`geowhoisasn-country` databases are no longer published upstream; these names
are kept as aliases of `origin-asn` and `server-country`.

Please follow the license of each database (GeoLite2 EULA, CC BY 4.0 for DB-IP,
CC BY-SA 4.0 for IPinfo, IP2Location and IPLocate, PDDL for the others).
