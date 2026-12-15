package normalize

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	readability "codeberg.org/readeck/go-readability/v2"
	"github.com/mmcdole/gofeed"
	"golang.org/x/net/html"
)

// Article extracts the main text of a news article with the pinned
// readability version. paywalled reports the schema.org marker
// "isAccessibleForFree": false; the text is then what a non-subscriber sees.
func Article(body []byte, pageURL *url.URL) (text string, paywalled bool, err error) {
	art, err := readability.FromReader(bytes.NewReader(body), pageURL)
	if err != nil {
		return "", false, fmt.Errorf("readability: %w", err)
	}
	var b strings.Builder
	if err := art.RenderText(&b); err != nil {
		return "", false, fmt.Errorf("readability: %w", err)
	}
	text = Text(art.Title() + "\n" + b.String())
	if text == "" {
		return "", false, errors.New("readability: empty text")
	}
	return text, isPaywalled(body), nil
}

var accessibleForFree = regexp.MustCompile(`(?i)"isAccessibleForFree"\s*:\s*"?(false|true)"?`)

func isPaywalled(body []byte) bool {
	for _, m := range accessibleForFree.FindAllSubmatch(body, -1) {
		if strings.EqualFold(string(m[1]), "false") {
			return true
		}
	}
	return false
}

// RSSItem returns the text of the feed item that links to link.
func RSSItem(feed []byte, link string) (string, error) {
	f, err := gofeed.NewParser().Parse(bytes.NewReader(feed))
	if err != nil {
		return "", err
	}
	for _, it := range f.Items {
		if !sameLink(it.Link, link) {
			continue
		}
		body := it.Content
		if body == "" {
			body = it.Description
		}
		root, err := html.Parse(strings.NewReader(body))
		if err != nil {
			return "", err
		}
		return Text(it.Title + "\n" + plainText(root)), nil
	}
	return "", errors.New("item not in feed")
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

// ErrNotPublicPost means the syndication answer is not a public post, such as
// a tombstone for a protected or removed post.
var ErrNotPublicPost = errors.New("not a public post")

// ErrLongPost means the post is longer than the syndication text. Its full text
// must come from XLongPost.
var ErrLongPost = errors.New("long post: syndication text is truncated")

type syndPost struct {
	Typename string `json:"__typename"`
	ID       string `json:"id_str"`
	Text     string `json:"text"`
	User     struct {
		ScreenName string `json:"screen_name"`
	} `json:"user"`
	Entities struct {
		URLs []struct {
			URL      string `json:"url"`
			Expanded string `json:"expanded_url"`
			Display  string `json:"display_url"`
		} `json:"urls"`
	} `json:"entities"`
	MediaDetails []struct {
		URL string `json:"url"`
	} `json:"mediaDetails"`
	NoteTweet json.RawMessage `json:"note_tweet"`
}

func parseSynd(body []byte) (syndPost, error) {
	var p syndPost
	if err := json.Unmarshal(body, &p); err != nil {
		return p, fmt.Errorf("x post: %w", err)
	}
	if p.Typename != "Tweet" || p.Text == "" || p.User.ScreenName == "" {
		return p, fmt.Errorf("%w: %q", ErrNotPublicPost, p.Typename)
	}
	return p, nil
}

// views returns the text with links expanded and the text as displayed by X,
// both without media links. Link targets differ between sources (http or
// https), so sources are compared on the displayed text.
func (p syndPost) views() (full, shown string) {
	full, shown = html.UnescapeString(p.Text), html.UnescapeString(p.Text)
	for _, u := range p.Entities.URLs {
		full = strings.ReplaceAll(full, u.URL, u.Expanded)
		shown = strings.ReplaceAll(shown, u.URL, u.Display)
	}
	for _, m := range p.MediaDetails {
		full = strings.ReplaceAll(full, m.URL, "")
		shown = strings.ReplaceAll(shown, m.URL, "")
	}
	return Text(full), Text(shown)
}

// XPost returns the text of a post from the cdn.syndication.twimg.com
// tweet-result answer: the author handle, then the post text with t.co links
// expanded and media links removed. It returns ErrLongPost for a post longer
// than the syndication text.
func XPost(synd []byte) (string, error) {
	p, err := parseSynd(synd)
	if err != nil {
		return "", err
	}
	if len(p.NoteTweet) > 0 && string(p.NoteTweet) != "null" {
		return "", ErrLongPost
	}
	full, _ := p.views()
	return Text("@" + p.User.ScreenName + "\n" + full), nil
}

// XLongPost returns the full text of a long post from the FxTwitter answer
// (api.fxtwitter.com/<handle>/status/<id>). FxTwitter is a third party, so its
// text is accepted only if, as displayed, it starts with the text X itself
// serves through syndication.
func XLongPost(synd, fx []byte) (string, error) {
	p, err := parseSynd(synd)
	if err != nil {
		return "", err
	}
	if len(p.NoteTweet) == 0 || string(p.NoteTweet) == "null" {
		return "", errors.New("x long post: not a long post")
	}
	var f struct {
		Tweet struct {
			ID     string `json:"id"`
			Author struct {
				ScreenName string `json:"screen_name"`
			} `json:"author"`
			RawText struct {
				Text   string `json:"text"`
				Facets []struct {
					Type        string `json:"type"`
					Original    string `json:"original"`
					Replacement string `json:"replacement"`
					Display     string `json:"display"`
				} `json:"facets"`
			} `json:"raw_text"`
		} `json:"tweet"`
	}
	if err := json.Unmarshal(fx, &f); err != nil {
		return "", fmt.Errorf("x long post: %w", err)
	}
	t := f.Tweet
	if t.ID != p.ID || !strings.EqualFold(t.Author.ScreenName, p.User.ScreenName) || t.RawText.Text == "" {
		return "", fmt.Errorf("x long post: FxTwitter answer is for %s/%s, want %s/%s", t.Author.ScreenName, t.ID, p.User.ScreenName, p.ID)
	}
	full, shown := t.RawText.Text, t.RawText.Text
	for _, fc := range t.RawText.Facets {
		if fc.Original == "" {
			continue
		}
		switch fc.Type {
		case "url":
			full = strings.ReplaceAll(full, fc.Original, fc.Replacement)
			shown = strings.ReplaceAll(shown, fc.Original, fc.Display)
		case "media":
			full = strings.ReplaceAll(full, fc.Original, "")
			shown = strings.ReplaceAll(shown, fc.Original, "")
		}
	}
	_, prefix := p.views()
	if !strings.HasPrefix(Text(shown), prefix) {
		return "", errors.New("x long post: FxTwitter text does not start with the syndication text")
	}
	return Text("@" + p.User.ScreenName + "\n" + full), nil
}
