package iptoasn

import "fmt"

type ASN struct {
	// AsNumber is 0 for ranges that are not routed.
	AsNumber string `json:"asNumber"`
	// CountryCode is the ISO 3166-1 alpha-2 code of the AS, or "None".
	CountryCode    string `json:"countryCode"`
	AsOrganization string `json:"asOrganization"`
}

func (a *ASN) String() string {
	return fmt.Sprintf("%s,%s,%s", a.AsNumber, a.CountryCode, a.AsOrganization)
}
