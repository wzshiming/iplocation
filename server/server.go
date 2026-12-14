package server

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strings"

	"github.com/wzshiming/iplocation"
	"github.com/wzshiming/iplocation/source"
)

type Server struct {
	source map[string]source.Source
	// trustProxy makes /api/ip/me use the X-Forwarded-For and X-Real-IP
	// headers set by a reverse proxy.
	trustProxy bool

	indexData   json.RawMessage
	sourcesData json.RawMessage
}

type paths struct {
	Paths []string `json:"paths"`
}

// Option configures a Server.
type Option func(s *Server)

// WithTrustProxy makes "me" lookups use the client address reported by a
// reverse proxy in the X-Forwarded-For or X-Real-IP header. Only enable it
// behind a proxy that sets them, as clients can forge them.
func WithTrustProxy(trust bool) Option {
	return func(s *Server) {
		s.trustProxy = trust
	}
}

func NewServer(source map[string]source.Source, opts ...Option) *Server {
	indexData, _ := json.Marshal(paths{
		Paths: []string{
			"/api/",
			"/api/sources",
			"/api/ip/{ip}/asn",
			"/api/ip/{ip}/country",
			"/api/ip/{ip}/city",
		},
	})

	names := make([]string, 0, len(source))
	for name := range source {
		names = append(names, name)
	}
	sort.Strings(names)
	sourcesData, _ := json.Marshal(names)

	s := &Server{
		source:      source,
		indexData:   indexData,
		sourcesData: sourcesData,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *Server) ServeMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/{$}", s.Index)
	mux.HandleFunc("GET /api/sources", s.Sources)
	mux.HandleFunc("GET /api/ip/{ip}/asn", s.ASN)
	mux.HandleFunc("GET /api/ip/{ip}/country", s.Country)
	mux.HandleFunc("GET /api/ip/{ip}/city", s.City)
	mux.HandleFunc("GET /api/", func(rw http.ResponseWriter, r *http.Request) {
		responseJSON(rw, http.StatusNotFound, errorResponse{"no such endpoint"})
	})
	return mux
}

func (s *Server) Index(rw http.ResponseWriter, r *http.Request) {
	responseJSON(rw, http.StatusOK, s.indexData)
}

// Sources lists the names of the sources, {provider}-{source}-{kind}.
func (s *Server) Sources(rw http.ResponseWriter, r *http.Request) {
	responseJSON(rw, http.StatusOK, s.sourcesData)
}

func (s *Server) ASN(rw http.ResponseWriter, r *http.Request) {
	s.infoGet(rw, r, "asn")
}

func (s *Server) Country(rw http.ResponseWriter, r *http.Request) {
	s.infoGet(rw, r, "country")
}

func (s *Server) City(rw http.ResponseWriter, r *http.Request) {
	s.infoGet(rw, r, "city")
}

func (s *Server) infoGet(rw http.ResponseWriter, r *http.Request, kind string) {
	qsource := r.URL.Query().Get("source")
	if qsource == "" {
		qsource = "geolite2"
	}
	qprovider := r.URL.Query().Get("provider")
	if qprovider == "" {
		qprovider = "sapics"
	}
	name := qprovider + "-" + qsource + "-" + kind

	src, ok := s.source[name]
	if !ok {
		responseJSON(rw, http.StatusNotFound, errorResponse{"unknown source " + name + ", see /api/sources"})
		return
	}

	ip := r.PathValue("ip")
	var (
		addr netip.Addr
		err  error
	)
	if ip == "me" {
		addr, err = s.clientAddr(r)
	} else {
		addr, err = netip.ParseAddr(ip)
		// ::ffff:a.b.c.d is looked up as a.b.c.d.
		addr = addr.Unmap()
	}
	if err != nil {
		responseJSON(rw, http.StatusBadRequest, errorResponse{err.Error()})
		return
	}

	data, err := src.Lookup(addr)
	if err != nil {
		if errors.Is(err, iplocation.ErrNotFound) {
			responseJSON(rw, http.StatusNotFound, errorResponse{err.Error()})
		} else {
			// The database could not be downloaded or read.
			responseJSON(rw, http.StatusServiceUnavailable, errorResponse{err.Error()})
		}
		return
	}

	responseJSON(rw, http.StatusOK, data)
}

// clientAddr returns the address of the client that sent r.
func (s *Server) clientAddr(r *http.Request) (netip.Addr, error) {
	if s.trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			// The first address is the client, the others are proxies.
			first, _, _ := strings.Cut(xff, ",")
			if addr, err := netip.ParseAddr(strings.TrimSpace(first)); err == nil {
				return addr.Unmap(), nil
			}
		}
		if xri := r.Header.Get("X-Real-IP"); xri != "" {
			if addr, err := netip.ParseAddr(strings.TrimSpace(xri)); err == nil {
				return addr.Unmap(), nil
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, err
	}
	return addr.Unmap(), nil
}

func responseJSON(rw http.ResponseWriter, statusCode int, v any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(statusCode)
	_ = json.NewEncoder(rw).Encode(v)
}

type errorResponse struct {
	Error string `json:"error"`
}
