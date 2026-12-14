package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/wzshiming/iplocation"
	"github.com/wzshiming/iplocation/source"
)

type fakeSource map[netip.Addr]string

func (f fakeSource) Lookup(addr netip.Addr) (any, error) {
	if addr == netip.MustParseAddr("192.0.2.1") {
		return nil, errors.New("unable to download")
	}
	v, ok := f[addr]
	if !ok {
		return nil, fmt.Errorf("%w: ip %s", iplocation.ErrNotFound, addr)
	}
	return map[string]string{"countryCode": v}, nil
}

func newTestServer(opts ...Option) http.Handler {
	src := fakeSource{
		netip.MustParseAddr("1.1.1.1"): "AU",
		netip.MustParseAddr("8.8.8.8"): "US",
	}
	return NewServer(map[string]source.Source{
		"sapics-geolite2-country": src,
		"tdulcet-dbip-country":    src,
	}, opts...).ServeMux()
}

func do(h http.Handler, method, target string, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	req.RemoteAddr = "8.8.8.8:1234"
	for k, v := range header {
		req.Header[k] = v
	}
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, req)
	return rw
}

func TestServer(t *testing.T) {
	h := newTestServer()
	tests := []struct {
		name, method, target string
		header               http.Header
		code                 int
		body                 string
	}{
		{"index", "GET", "/api/", nil, 200, `"/api/sources"`},
		{"sources", "GET", "/api/sources", nil, 200, `["sapics-geolite2-country","tdulcet-dbip-country"]`},
		{"lookup", "GET", "/api/ip/1.1.1.1/country", nil, 200, `"AU"`},
		{"provider", "GET", "/api/ip/1.1.1.1/country?provider=tdulcet&source=dbip", nil, 200, `"AU"`},
		{"mapped", "GET", "/api/ip/::ffff:1.1.1.1/country", nil, 200, `"AU"`},
		{"me", "GET", "/api/ip/me/country", nil, 200, `"US"`},
		{"me ignores proxy headers", "GET", "/api/ip/me/country", http.Header{"X-Forwarded-For": {"1.1.1.1"}}, 200, `"US"`},
		{"not found", "GET", "/api/ip/9.9.9.9/country", nil, 404, "not found"},
		{"unknown source", "GET", "/api/ip/1.1.1.1/city", nil, 404, "unknown source sapics-geolite2-city"},
		{"bad ip", "GET", "/api/ip/nope/country", nil, 400, "error"},
		{"unavailable", "GET", "/api/ip/192.0.2.1/country", nil, 503, "unable to download"},
		{"no endpoint", "GET", "/api/foo", nil, 404, "no such endpoint"},
		{"method", "POST", "/api/ip/1.1.1.1/country", nil, 405, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rw := do(h, tt.method, tt.target, tt.header)
			if rw.Code != tt.code {
				t.Errorf("code = %d; want %d (body %s)", rw.Code, tt.code, rw.Body)
			}
			if !strings.Contains(rw.Body.String(), tt.body) {
				t.Errorf("body = %s; want it to contain %s", rw.Body, tt.body)
			}
			if tt.code != 405 && rw.Header().Get("Content-Type") != "application/json" {
				t.Errorf("content type = %q", rw.Header().Get("Content-Type"))
			}
		})
	}
}

func TestServerTrustProxy(t *testing.T) {
	h := newTestServer(WithTrustProxy(true))
	for _, header := range []http.Header{
		{"X-Forwarded-For": {"1.1.1.1, 10.0.0.1"}},
		{"X-Real-Ip": {"1.1.1.1"}},
	} {
		rw := do(h, "GET", "/api/ip/me/country", header)
		var got map[string]string
		_ = json.Unmarshal(rw.Body.Bytes(), &got)
		if rw.Code != 200 || got["countryCode"] != "AU" {
			t.Errorf("%v: code %d body %s", header, rw.Code, rw.Body)
		}
	}
}
