package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func get(t *testing.T, s *Server, from, target string) (int, string, http.Header) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, target, nil)
	r.RemoteAddr = from + ":40000"
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	body, _ := io.ReadAll(w.Result().Body)
	return w.Code, string(body), w.Result().Header
}

func post(t *testing.T, s *Server, f string) int {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, control, strings.NewReader(f))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w.Code
}

func TestPageLifecycle(t *testing.T) {
	s := NewServer()
	if code, _, _ := get(t, s, "10.0.0.1", "/terms"); code != http.StatusNotFound {
		t.Fatalf("unknown page: %d", code)
	}
	if code := post(t, s, `{"path":"/terms","headers":{"Content-Type":"text/html"},"body":"<p>v1</p>"}`); code != http.StatusNoContent {
		t.Fatalf("set: %d", code)
	}
	code, body, h := get(t, s, "10.0.0.1", "/terms")
	if code != http.StatusOK || body != "<p>v1</p>" || h.Get("Content-Type") != "text/html" {
		t.Fatalf("v1: %d %q %q", code, body, h.Get("Content-Type"))
	}
	post(t, s, `{"path":"/terms","body":"<p>v2</p>"}`)
	if _, body, _ := get(t, s, "10.0.0.1", "/terms"); body != "<p>v2</p>" {
		t.Fatalf("modified: %q", body)
	}
	post(t, s, `{"path":"/terms","status":410,"body":""}`)
	if code, _, _ := get(t, s, "10.0.0.1", "/terms"); code != http.StatusGone {
		t.Fatalf("deleted: %d", code)
	}
	post(t, s, `{"path":"/old","status":301,"headers":{"Location":"/terms"},"body":""}`)
	if code, _, h := get(t, s, "10.0.0.1", "/old"); code != http.StatusMovedPermanently || h.Get("Location") != "/terms" {
		t.Fatalf("redirect: %d %q", code, h.Get("Location"))
	}
}

func TestPerWitness(t *testing.T) {
	s := NewServer()
	s.LookupHost = func(_ context.Context, host string) ([]string, error) {
		if host == "w3" {
			return []string{"10.0.0.3"}, nil
		}
		return nil, errors.New("no such host")
	}
	post(t, s, `{"path":"/news","body":"same for all"}`)
	if code := post(t, s, `{"path":"/news","for":"w3","body":"only w3"}`); code != http.StatusNoContent {
		t.Fatalf("set for w3: %d", code)
	}
	post(t, s, `{"path":"/news","for":"10.0.0.4","status":403,"body":"blocked"}`)
	for from, want := range map[string]string{"10.0.0.1": "same for all", "10.0.0.3": "only w3", "10.0.0.4": "blocked"} {
		if _, body, _ := get(t, s, from, "/news"); body != want {
			t.Errorf("%s: %q, want %q", from, body, want)
		}
	}
	if code, _, _ := get(t, s, "10.0.0.4", "/news"); code != http.StatusForbidden {
		t.Errorf("blocked robot: %d", code)
	}
	if code := post(t, s, `{"path":"/news","for":"w9","body":"x"}`); code != http.StatusBadRequest {
		t.Errorf("unknown witness: %d", code)
	}
}

func TestQueryMatch(t *testing.T) {
	s := NewServer()
	post(t, s, `{"path":"/tweet-result?id=10","body":"post 10"}`)
	post(t, s, `{"path":"/tweet-result?id=10&lang=en","body":"post 10 in English"}`)
	cases := map[string]string{
		"/tweet-result?id=10&lang=en&token=4abc": "post 10 in English",
		"/tweet-result?token=4abc&id=10":         "post 10",
	}
	for target, want := range cases {
		if _, body, _ := get(t, s, "10.0.0.1", target); body != want {
			t.Errorf("%s: %q, want %q", target, body, want)
		}
	}
	if code, _, _ := get(t, s, "10.0.0.1", "/tweet-result?id=11&lang=en"); code != http.StatusNotFound {
		t.Errorf("other post: %d", code)
	}
	if code := post(t, s, `{"path":"/x?id=%ZZ","body":"catch-all"}`); code != http.StatusBadRequest {
		t.Errorf("malformed query accepted: %d", code)
	}
	if code, _, _ := get(t, s, "10.0.0.1", "/x?id=10"); code != http.StatusNotFound {
		t.Errorf("malformed fixture matched /x?id=10: %d", code)
	}
	post(t, s, `{"path":"/tweet-result?id=10&token=4abc","body":"ambiguous"}`)
	if code, _, _ := get(t, s, "10.0.0.1", "/tweet-result?id=10&lang=en&token=4abc"); code != http.StatusInternalServerError {
		t.Errorf("two equal fixtures: %d", code)
	}
}

func TestControl(t *testing.T) {
	s := NewServer()
	for _, bad := range []string{
		`{"path":"terms","body":""}`,
		`{"path":"/_fixtures","body":""}`,
		`{"path":"http://example.com/terms","body":""}`,
		`{"path":"/terms","status":42,"body":""}`,
		`{"path":"/terms","status":101,"body":""}`,
		`{"path":"/terms","body":"` + strings.Repeat("a", maxFixture) + `"}`,
		`{"path":"/terms","body":"","extra":1}`,
		`not json`,
	} {
		if code := post(t, s, bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
	post(t, s, `{"path":"/a","body":"a"}`)
	post(t, s, `{"path":"/b","body":"b"}`)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, control, nil))
	var list []Fixture
	if err := json.NewDecoder(w.Body).Decode(&list); err != nil || len(list) != 2 || list[0].Path != "/a" {
		t.Fatalf("list: %v %+v", err, list)
	}
	w = httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, control, nil))
	if code, _, _ := get(t, s, "10.0.0.1", "/a"); w.Code != http.StatusNoContent || code != http.StatusNotFound {
		t.Fatalf("reset: %d, then %d", w.Code, code)
	}
	w = httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/a", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("post to a page: %d", w.Code)
	}
}
