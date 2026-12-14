package iplocate

import "fmt"

type Country struct {
	ContinentCode string `json:"continentCode"`
	// CountryCode is the two-letter code defined in ISO 3166-1 alpha-2.
	CountryCode string `json:"countryCode"`
	CountryName string `json:"countryName"`
}

func (c *Country) String() string {
	return c.CountryCode
}

type ASN struct {
	AsNumber       string `json:"asNumber"`
	CountryCode    string `json:"countryCode"`
	Name           string `json:"name"`
	AsOrganization string `json:"asOrganization"`
	Domain         string `json:"domain,omitempty"`
}

func (a *ASN) String() string {
	return fmt.Sprintf("%s,%s", a.AsNumber, a.AsOrganization)
}
