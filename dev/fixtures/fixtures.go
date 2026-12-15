// Package main serves the fake internet of the local scenarios: any page, X
// answer or blocked robot, set at runtime through /_fixtures, for every
// witness or for one of them.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
)

// Fixture is the answer to GET requests for Path. A query in Path must be
// part of the request query; other request parameters are ignored. For limits
// the fixture to the witness at that host name or IP address.
type Fixture struct {
	Path    string            `json:"path"`
	For     string            `json:"for,omitempty"`
	Status  int               `json:"status,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body"`
}

type entry struct {
	path   string
	query  url.Values
	client string
	fix    Fixture
}

func (e entry) key() string { return e.path + "?" + e.query.Encode() + "#" + e.client }

// Server holds the fixtures. Requests that match none get a 404.
type Server struct {
	mu      sync.Mutex
	entries map[string]entry
	// LookupHost resolves For to the addresses the witness connects from.
	LookupHost func(ctx context.Context, host string) ([]string, error)
}

func NewServer() *Server {
	return &Server{entries: map[string]entry{}, LookupHost: net.DefaultResolver.LookupHost}
}

const (
	control    = "/_fixtures"
	maxFixture = 8 << 20
)

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == control {
		s.control(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	fix, err := s.match(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if fix == nil {
		http.NotFound(w, r)
		return
	}
	for k, v := range fix.Headers {
		w.Header().Set(k, v)
	}
	status := fix.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte(fix.Body))
}

func (s *Server) control(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var f Fixture
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxFixture))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&f); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.Set(r.Context(), f); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case http.MethodDelete:
		s.mu.Lock()
		s.entries = map[string]entry{}
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case http.MethodGet:
		s.mu.Lock()
		list := make([]Fixture, 0, len(s.entries))
		keys := make([]string, 0, len(s.entries))
		for k := range s.entries {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			list = append(list, s.entries[k].fix)
		}
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(list)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// Set adds f, or replaces the fixture with the same path, query and witness.
func (s *Server) Set(ctx context.Context, f Fixture) error {
	u, err := url.Parse(f.Path)
	if err != nil || !strings.HasPrefix(u.Path, "/") || u.Path == control || u.Host != "" || u.Fragment != "" {
		return fmt.Errorf("path %q: must be an absolute path, other than %s", f.Path, control)
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return fmt.Errorf("path %q: query: %w", f.Path, err)
	}
	if f.Status != 0 && (f.Status < 200 || f.Status > 599) {
		return fmt.Errorf("status %d", f.Status)
	}
	clients := []string{""}
	if f.For != "" {
		if clients, err = s.addresses(ctx, f.For); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range clients {
		e := entry{path: u.Path, query: query, client: c, fix: f}
		s.entries[e.key()] = e
	}
	return nil
}

func (s *Server) addresses(ctx context.Context, host string) ([]string, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []string{ip.String()}, nil
	}
	addrs, err := s.LookupHost(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("for %q: %w", host, err)
	}
	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		if ip := net.ParseIP(a); ip != nil {
			out = append(out, ip.String())
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("for %q: no address", host)
	}
	return out, nil
}

// match returns the fixture for r: one set for this witness wins over one
// set for all, then the one with the most query parameters. Two fixtures
// left equal are an error, not a silent pick.
func (s *Server) match(r *http.Request) (*Fixture, error) {
	client := ""
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		if ip := net.ParseIP(host); ip != nil {
			client = ip.String()
		}
	}
	query := r.URL.Query()
	s.mu.Lock()
	defer s.mu.Unlock()
	var best []entry
	rank := func(e entry) int {
		n := len(e.query)
		if e.client != "" {
			n += 1 << 16
		}
		return n
	}
	for _, e := range s.entries {
		if e.path != r.URL.Path || (e.client != "" && e.client != client) || !within(e.query, query) {
			continue
		}
		switch {
		case len(best) == 0 || rank(e) > rank(best[0]):
			best = []entry{e}
		case rank(e) == rank(best[0]):
			best = append(best, e)
		}
	}
	switch len(best) {
	case 0:
		return nil, nil
	case 1:
		f := best[0].fix
		return &f, nil
	}
	return nil, fmt.Errorf("%d fixtures match %s equally", len(best), r.URL.RequestURI())
}

func within(want, got url.Values) bool {
	for k, vs := range want {
		g := got[k]
		if len(g) != len(vs) {
			return false
		}
		for i := range vs {
			if g[i] != vs[i] {
				return false
			}
		}
	}
	return true
}
