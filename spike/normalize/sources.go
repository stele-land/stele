package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	readability "codeberg.org/readeck/go-readability/v2"
	"github.com/mmcdole/gofeed"
	"golang.org/x/net/html"
)

// Fixed request headers: every witness must ask for the same thing.
const (
	userAgent      = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"
	acceptLanguage = "en-US,en;q=0.9,fr;q=0.8"
)

var client = &http.Client{Timeout: 30 * time.Second}

// Page is what one fetch returns.
type Page struct {
	FinalURL string
	Status   int
	Body     []byte
}

func get(u string) (Page, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return Page{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", acceptLanguage)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return Page{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	p := Page{FinalURL: resp.Request.URL.String(), Status: resp.StatusCode, Body: body}
	if err != nil {
		return p, err
	}
	if resp.StatusCode != http.StatusOK {
		return p, fmt.Errorf("http %d", resp.StatusCode)
	}
	return p, nil
}

// Result is one row of a run.
type Result struct {
	ID, Kind, Name, URL string
	FinalURL            string
	Status              int
	RawHash             string
	TextHash            string
	TextLen             int
	AltHash             string // RSS item (articles) or oEmbed (X)
	Paywalled           bool   // schema.org isAccessibleForFree is false
	Err                 string
	Text                string
	Raw                 []byte
}

func fetchOTA(src Source, declDir string) Result {
	r := Result{ID: src.ID, Kind: src.Kind, Name: src.Name, URL: src.URL}
	doc, err := loadOTA(declDir, src.Ref)
	if err != nil {
		r.Err = err.Error()
		return r
	}
	p, err := get(doc.Fetch)
	r.FinalURL, r.Status, r.Raw = p.FinalURL, p.Status, p.Body
	r.RawHash = Hash(p.Body)
	if err != nil {
		r.Err = err.Error()
		return r
	}
	root, err := html.Parse(bytes.NewReader(p.Body))
	if err != nil {
		r.Err = err.Error()
		return r
	}
	text, err := ExtractOTA(root, doc)
	if err != nil {
		r.Err = err.Error()
		return r
	}
	r.setText(text)
	return r
}

func fetchArticle(src Source) Result {
	r := Result{ID: src.ID, Kind: src.Kind, Name: src.Name, URL: src.URL}
	p, err := get(src.URL)
	r.FinalURL, r.Status, r.Raw = p.FinalURL, p.Status, p.Body
	r.RawHash = Hash(p.Body)
	if err != nil {
		r.Err = err.Error()
	} else {
		r.Paywalled = isPaywalled(p.Body)
		u, _ := url.Parse(src.URL)
		art, perr := readability.FromReader(bytes.NewReader(p.Body), u)
		if perr != nil {
			r.Err = "readability: " + perr.Error()
		} else {
			var b strings.Builder
			if rerr := art.RenderText(&b); rerr != nil {
				r.Err = "readability: " + rerr.Error()
			} else {
				r.setText(art.Title() + "\n" + b.String())
			}
		}
	}
	// Second path: the RSS item itself (the contract's last fallback).
	if t, err := rssItemText(src.Ref, src.URL); err == nil {
		r.AltHash = Hash([]byte(NormalizeText(t)))
	}
	return r
}

// isPaywalled reads the schema.org marker that publishers set for search
// engines on subscriber-only content: "isAccessibleForFree": false.
// Witnesses then certify only the public part and flag the receipt.
var accessibleForFree = regexp.MustCompile(`(?i)"isAccessibleForFree"\s*:\s*"?(false|true)"?`)

func isPaywalled(body []byte) bool {
	for _, m := range accessibleForFree.FindAllSubmatch(body, -1) {
		if strings.EqualFold(string(m[1]), "false") {
			return true
		}
	}
	return false
}

func parseFeed(feedURL string) (*gofeed.Feed, error) {
	p, err := get(feedURL)
	if err != nil {
		return nil, err
	}
	return gofeed.NewParser().Parse(bytes.NewReader(p.Body))
}

func rssItemText(feedURL, link string) (string, error) {
	f, err := parseFeed(feedURL)
	if err != nil {
		return "", err
	}
	for _, it := range f.Items {
		if sameLink(it.Link, link) {
			body := it.Content
			if body == "" {
				body = it.Description
			}
			root, err := html.Parse(strings.NewReader(body))
			if err != nil {
				return "", err
			}
			return it.Title + "\n" + plainText(root), nil
		}
	}
	return "", errors.New("item no longer in feed")
}

func sameLink(a, b string) bool {
	strip := func(s string) string {
		s = strings.TrimSpace(s)
		if i := strings.IndexAny(s, "?#"); i >= 0 {
			s = s[:i]
		}
		return strings.TrimSuffix(s, "/")
	}
	return strip(a) == strip(b)
}

// skipLink drops live blogs and videos, which change by design.
var skipLink = regexp.MustCompile(`(?i)(/live/|/direct|en-direct|/video|/videos/|/podcast)`)

// pickArticle returns the first article link of a feed.
func pickArticle(feedURL string) (string, error) {
	f, err := parseFeed(feedURL)
	if err != nil {
		return "", err
	}
	for _, it := range f.Items {
		if it.Link != "" && !skipLink.MatchString(it.Link) {
			return it.Link, nil
		}
	}
	return "", errors.New("no usable item")
}

var tweetID = regexp.MustCompile(`/status/(\d+)`)

// syndicationToken mirrors the token computed by react-tweet; the server
// does not seem to check it, but we send the expected value anyway.
func syndicationToken(id string) string {
	n, _ := strconv.ParseFloat(id, 64)
	// toString(36) of the float: integer part and a few fractional digits.
	ip, fp := math.Modf(n / 1e15 * math.Pi)
	out := strconv.FormatInt(int64(ip), 36)
	frac := ""
	for i := 0; i < 10 && fp > 0; i++ {
		fp *= 36
		d, f := math.Modf(fp)
		frac += strconv.FormatInt(int64(d), 36)
		fp = f
	}
	return strings.ReplaceAll(strings.ReplaceAll(out+frac, "0", ""), ".", "")
}

func fetchX(src Source) Result {
	r := Result{ID: src.ID, Kind: src.Kind, Name: src.Name, URL: src.URL}
	m := tweetID.FindStringSubmatch(src.URL)
	if m == nil {
		r.Err = "no post id in url"
		return r
	}
	id := m[1]
	api := "https://cdn.syndication.twimg.com/tweet-result?id=" + id + "&lang=en&token=" + syndicationToken(id)
	p, err := get(api)
	r.FinalURL, r.Status, r.Raw = p.FinalURL, p.Status, p.Body
	r.RawHash = Hash(p.Body)
	if err != nil {
		r.Err = err.Error()
	} else {
		var t struct {
			Typename string `json:"__typename"`
			Text     string `json:"text"`
			User     struct {
				ScreenName string `json:"screen_name"`
			} `json:"user"`
		}
		if err := json.Unmarshal(p.Body, &t); err != nil {
			r.Err = "json: " + err.Error()
		} else if t.Typename != "Tweet" || t.Text == "" {
			r.Err = "not a public post: " + t.Typename
		} else {
			r.setText("@" + t.User.ScreenName + "\n" + html.UnescapeString(t.Text))
		}
	}
	// Second path: oEmbed.
	if t, err := oembedText(src.URL); err == nil {
		r.AltHash = Hash([]byte(NormalizeText(t)))
	}
	return r
}

// latestPosts finds the newest original posts of an X account (no reposts,
// no replies) without any API key. Discovery is not trusted: it only
// proposes post URLs, and every witness then fetches each post itself.
//
// Free sources fail often (FxTwitter answers about one call in two, the
// syndication timeline answers 429), so each one is retried.
func latestPosts(handle string, n int) ([]string, string, error) {
	sources := []struct {
		name  string
		tries int
		fn    func(string) ([]string, error)
	}{
		{"fxtwitter", 6, fxTimeline},
		{"syndication", 2, syndicationTimeline},
	}
	var errs []string
	for _, s := range sources {
		for i := 1; i <= s.tries; i++ {
			ids, err := s.fn(handle)
			if err == nil && len(ids) > 0 {
				// Post ids grow with time: newest first, so a pinned old post
				// does not win over the latest ones.
				sort.Slice(ids, func(i, j int) bool {
					if len(ids[i]) != len(ids[j]) {
						return len(ids[i]) > len(ids[j])
					}
					return ids[i] > ids[j]
				})
				urls := make([]string, 0, n)
				for _, id := range ids {
					if len(urls) == n {
						break
					}
					urls = append(urls, "https://x.com/"+handle+"/status/"+id)
				}
				return urls, fmt.Sprintf("%s, try %d", s.name, i), nil
			}
			if err == nil {
				err = errors.New("no original post")
			}
			errs = append(errs, fmt.Sprintf("%s#%d: %v", s.name, i, err))
			time.Sleep(3 * time.Second)
		}
	}
	return nil, "", errors.New(strings.Join(errs, "; "))
}

// fxTimeline reads FxTwitter's public profile timeline (api.fxtwitter.com).
func fxTimeline(handle string) ([]string, error) {
	p, err := get("https://api.fxtwitter.com/2/profile/" + url.PathEscape(handle) + "/statuses")
	if err != nil {
		return nil, err
	}
	var d struct {
		Results []struct {
			ID     string `json:"id"`
			Author struct {
				ScreenName string `json:"screen_name"`
			} `json:"author"`
			ReplyingTo any `json:"replying_to"`
		} `json:"results"`
	}
	if err := json.Unmarshal(p.Body, &d); err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range d.Results {
		if strings.EqualFold(r.Author.ScreenName, handle) && r.ReplyingTo == nil {
			ids = append(ids, r.ID)
		}
	}
	return ids, nil
}

// syndicationTimeline reads the embedded-timeline page, which carries the
// latest posts in its __NEXT_DATA__ JSON. X rate-limits it heavily (429).
func syndicationTimeline(handle string) ([]string, error) {
	p, err := get("https://syndication.twitter.com/srv/timeline-profile/screen-name/" + url.PathEscape(handle))
	if err != nil {
		return nil, err
	}
	m := regexp.MustCompile(`(?s)<script id="__NEXT_DATA__" type="application/json">(.*?)</script>`).FindSubmatch(p.Body)
	if m == nil {
		return nil, errors.New("no timeline data")
	}
	var d struct {
		Props struct {
			PageProps struct {
				Timeline struct {
					Entries []struct {
						Content struct {
							Tweet struct {
								IDStr string `json:"id_str"`
								User  struct {
									ScreenName string `json:"screen_name"`
								} `json:"user"`
								InReplyTo string `json:"in_reply_to_status_id_str"`
							} `json:"tweet"`
						} `json:"content"`
					} `json:"entries"`
				} `json:"timeline"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal(m[1], &d); err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range d.Props.PageProps.Timeline.Entries {
		t := e.Content.Tweet
		if strings.EqualFold(t.User.ScreenName, handle) && t.InReplyTo == "" && t.IDStr != "" {
			ids = append(ids, t.IDStr)
		}
	}
	return ids, nil
}

func oembedText(postURL string) (string, error) {
	p, err := get("https://publish.x.com/oembed?omit_script=1&dnt=true&url=" + url.QueryEscape(postURL))
	if err != nil {
		return "", err
	}
	var o struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(p.Body, &o); err != nil {
		return "", err
	}
	root, err := html.Parse(strings.NewReader(o.HTML))
	if err != nil {
		return "", err
	}
	n, err := first(root, "blockquote > p")
	if err != nil {
		return "", err
	}
	return plainText(n), nil
}

func (r *Result) setText(t string) {
	r.Text = NormalizeText(t)
	r.TextHash = Hash([]byte(r.Text))
	r.TextLen = len(r.Text)
}
