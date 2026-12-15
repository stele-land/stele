// Package page observes web pages: terms of service through their Open Terms
// Archive declaration, other pages through the main-text extractor.
package page

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stele-land/stele/witness/normalize"
)

// Status values signed in receipts (docs/CONTRACT.md).
const (
	Available uint8 = 1
	Deleted   uint8 = 2
)

// Every witness sends the same request, so that servers answer them alike.
const (
	userAgent      = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"
	acceptLanguage = "en-US,en;q=0.9,fr;q=0.8"
	accept         = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	maxBody        = 20 << 20
)

type Observation struct {
	Status uint8
	Text   string
	// Paywalled is set when the page declares isAccessibleForFree: false.
	// The text is then what a non-subscriber sees.
	Paywalled bool
}

type Client struct {
	HTTP *http.Client
	// Declaration returns the Open Terms Archive declaration of a URL.
	Declaration func(pageURL string) (normalize.OTADoc, bool)
}

func NewClient() *Client {
	return &Client{
		HTTP:        &http.Client{Timeout: 30 * time.Second},
		Declaration: normalize.OTAFor,
	}
}

// ErrRedirected is returned when a page without a declaration now redirects
// to another page. It is not signed: a publisher that deletes an article may
// redirect it to its home page, and one that edits a headline often changes
// the URL too. Terms pages often redirect (language, new path); their
// declaration selects the content, so their redirects are followed.
var ErrRedirected = errors.New("page redirects to another page")

// ErrRedirectMissing is returned when a declared page redirects to another
// page that answers 404 or 410. Only the page itself missing is a deletion: a
// broken language redirect says nothing about the original page.
var ErrRedirectMissing = errors.New("page redirects to a missing page")

// Observe fetches pageURL once. A 404 or 410 on the page itself is a deletion;
// any other failure is an error, and the witness does not sign.
func (c *Client) Observe(ctx context.Context, pageURL string) (Observation, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return Observation{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", acceptLanguage)
	req.Header.Set("Accept", accept)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Observation{}, err
	}
	defer resp.Body.Close()
	final := resp.Request.URL
	doc, declared := c.Declaration(pageURL)
	if !declared && !samePage(req.URL, final) {
		return Observation{}, fmt.Errorf("%s: %w: %s", pageURL, ErrRedirected, final)
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		if !samePage(req.URL, final) {
			return Observation{}, fmt.Errorf("%s: %w: %s answers %d", pageURL, ErrRedirectMissing, final, resp.StatusCode)
		}
		return Observation{Status: Deleted}, nil
	default:
		return Observation{}, fmt.Errorf("%s: http %d", pageURL, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return Observation{}, err
	}
	if len(body) > maxBody {
		return Observation{}, fmt.Errorf("%s: page larger than %d bytes", pageURL, maxBody)
	}
	if declared {
		text, err := normalize.OTA(body, doc)
		if err != nil {
			return Observation{}, fmt.Errorf("%s: %w", pageURL, err)
		}
		return Observation{Status: Available, Text: text}, nil
	}
	text, paywalled, err := normalize.Article(body, final)
	if err != nil {
		return Observation{}, fmt.Errorf("%s: %w", pageURL, err)
	}
	return Observation{Status: Available, Text: text, Paywalled: paywalled}, nil
}

// samePage ignores what a redirect may change without moving the page: the
// scheme, a "www." prefix, a trailing slash and the fragment.
func samePage(a, b *url.URL) bool {
	key := func(u *url.URL) string {
		return strings.TrimPrefix(strings.ToLower(u.Host), "www.") +
			strings.TrimSuffix(u.EscapedPath(), "/") + "?" + u.RawQuery
	}
	return key(a) == key(b)
}
