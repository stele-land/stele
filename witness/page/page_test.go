package page

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stele-land/stele/witness/normalize"
)

const article = `<html><head><title>Rates stay put</title></head><body><nav>Menu</nav>
<article><h1>Rates stay put</h1><p>The central bank kept its main rate unchanged on Thursday, as most economists expected after a quiet month.</p>
<p>Its governor said inflation was slowing but that it was too early to cut, and that the next decision would depend on the data.</p></article>
<footer>Footer</footer></body></html>`

const terms = `<html><body><div class="ad">Promo</div><main id="tos"><h1>Terms</h1><p>Be nice.</p></main></body></html>`

func server(t *testing.T) (*Client, string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/news/rates", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != userAgent || r.Header.Get("Accept-Language") != acceptLanguage {
			http.Error(w, "unexpected headers", http.StatusBadRequest)
			return
		}
		w.Write([]byte(article))
	})
	mux.HandleFunc("/news/rates/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(article)) })
	mux.HandleFunc("/slash", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/news/rates/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/news/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/news/rates", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/legal/old-terms", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/legal/terms", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/legal/terms", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(terms)) })
	mux.HandleFunc("/legal/lang", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/legal/fr/terms", http.StatusFound)
	})
	mux.HandleFunc("/legal/lang-gone", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/gone", http.StatusFound)
	})
	mux.HandleFunc("/legal/removed", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusGone) })
	mux.HandleFunc("/gone", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusGone) })
	mux.HandleFunc("/to-missing", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/nowhere", http.StatusFound) })
	mux.HandleFunc("/blocked", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) })
	mux.HandleFunc("/busy", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTooManyRequests) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	decl, err := normalize.ParseOTA([]byte(`{"name":"E","terms":{"Terms of Service":{"fetch":"`+srv.URL+`/legal/terms","select":"#tos"}}}`), "Terms of Service")
	if err != nil {
		t.Fatal(err)
	}
	c := NewClient()
	c.Declaration = func(u string) (normalize.OTADoc, bool) {
		return decl, strings.HasPrefix(u, srv.URL+"/legal/")
	}
	return c, srv.URL
}

func TestObserveAvailable(t *testing.T) {
	c, base := server(t)
	obs, err := c.Observe(context.Background(), base+"/news/rates")
	if err != nil || obs.Status != Available || !strings.HasPrefix(obs.Text, "Rates stay put The central bank") || strings.Contains(obs.Text, "Menu") || strings.Contains(obs.Text, "Footer") {
		t.Fatalf("article: %+v, %v", obs, err)
	}
	if moved, err := c.Observe(context.Background(), base+"/slash"); !errors.Is(err, ErrRedirected) {
		t.Fatalf("redirect to another path: %+v, %v", moved, err)
	}
	slash, err := c.Observe(context.Background(), base+"/news/rates/")
	if err != nil || slash.Text != obs.Text {
		t.Fatalf("trailing slash: %+v, %v", slash, err)
	}

	tos, err := c.Observe(context.Background(), base+"/legal/terms")
	if err != nil || tos.Status != Available || tos.Text != "Terms Be nice." {
		t.Fatalf("terms through the declaration: %+v, %v", tos, err)
	}
	moved, err := c.Observe(context.Background(), base+"/legal/old-terms")
	if err != nil || moved.Text != tos.Text {
		t.Fatalf("declared page that redirects: %+v, %v", moved, err)
	}
}

func TestObserveDeleted(t *testing.T) {
	c, base := server(t)
	for _, p := range []string{"/missing", "/gone", "/legal/missing", "/legal/removed"} {
		obs, err := c.Observe(context.Background(), base+p)
		if err != nil || obs.Status != Deleted || obs.Text != "" {
			t.Errorf("%s: %+v, %v", p, obs, err)
		}
	}
}

func TestObserveRejects(t *testing.T) {
	c, base := server(t)
	for _, p := range []string{"/news/old", "/to-missing"} {
		if obs, err := c.Observe(context.Background(), base+p); !errors.Is(err, ErrRedirected) {
			t.Errorf("%s: %+v, %v, want ErrRedirected", p, obs, err)
		}
	}
	for _, p := range []string{"/blocked", "/busy"} {
		if obs, err := c.Observe(context.Background(), base+p); err == nil {
			t.Errorf("%s: %+v, want an error", p, obs)
		}
	}
}

func TestSamePage(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"http://example.com/a", "https://www.example.com/a/", true},
		{"https://example.com/a#top", "https://example.com/a", true},
		{"https://example.com/a", "https://example.com/b", false},
		{"https://example.com/a?id=1", "https://example.com/a?id=2", false},
		{"https://example.com/a", "https://other.com/a", false},
	} {
		a, b := mustURL(t, tc.a), mustURL(t, tc.b)
		if got := samePage(a, b); got != tc.want {
			t.Errorf("samePage(%s, %s) = %v", tc.a, tc.b, got)
		}
	}
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestDeclaredRedirectToMissingPage(t *testing.T) {
	c, base := server(t)
	for _, p := range []string{"/legal/lang", "/legal/lang-gone"} {
		if obs, err := c.Observe(context.Background(), base+p); !errors.Is(err, ErrRedirectMissing) {
			t.Errorf("%s: %+v, %v, want ErrRedirectMissing", p, obs, err)
		}
	}
}
