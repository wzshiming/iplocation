package sapics

import "testing"

func TestSourceURL(t *testing.T) {
	tests := []struct {
		source, v, want string
	}{
		{"user-country", "ipv4", baseURL + "/user-country-ipv4-num.csv"},
		{"origin-asn", "ipv6", baseURL + "/origin-asn-ipv6-num.csv"},
		{"geolite2-city", "ipv4", baseURL + "/geolite2-city-ipv4-num.csv.gz"},
		{"dbip-city", "ipv6", baseURL + "/dbip-city-ipv6-num.csv.gz"},
	}
	for _, tt := range tests {
		if got := sourceURL(tt.source, tt.v); got != tt.want {
			t.Errorf("sourceURL(%q, %q) = %q; want %q", tt.source, tt.v, got, tt.want)
		}
	}
}
