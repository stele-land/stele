// Package xpost observes X posts for witnesses: it fetches a post, follows its
// edits, tells a deletion from an unavailable account, and computes when to
// check it again.
package xpost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/stele-land/stele/witness/normalize"
)

// Status values signed in receipts (docs/CONTRACT.md).
const (
	Available          uint8 = 1
	Deleted            uint8 = 2
	AccountUnavailable uint8 = 3
)

type Observation struct {
	Status uint8
	// PostID is the version that was read: the latest edit of the post.
	PostID string
	// Text is the normalized text when Status is Available.
	Text string
}

type Client struct {
	HTTP           *http.Client
	SyndicationURL string
	FxTwitterURL   string
	FxTries        int
	FxPause        time.Duration
}

func NewClient() *Client {
	return &Client{
		HTTP:           &http.Client{Timeout: 15 * time.Second},
		SyndicationURL: "https://cdn.syndication.twimg.com",
		FxTwitterURL:   "https://api.fxtwitter.com",
		FxTries:        6,
		FxPause:        3 * time.Second,
	}
}

var errMissing = errors.New("post not found")

// Observe reads post id of handle. probeID is another post of the same account
// that is known to exist: after a 404 it tells a deleted post (the probe still
// answers) from an unavailable account (it does not). Any other failure is an
// error, and the witness must not sign for that window.
func (c *Client) Observe(ctx context.Context, handle, id, probeID string) (Observation, error) {
	body, err := c.syndication(ctx, id)
	if errors.Is(err, errMissing) {
		return c.missing(ctx, handle, id, probeID)
	}
	if err != nil {
		return Observation{}, err
	}
	if obs, ok, err := c.tombstone(ctx, handle, id, body); ok {
		return obs, err
	}
	meta, err := parseMeta(body, handle, id)
	if err != nil {
		return Observation{}, err
	}
	if meta.IsStaleEdit {
		latest := meta.latestEdit()
		if latest == "" || latest == id {
			return Observation{}, fmt.Errorf("post %s: stale edit without a newer version", id)
		}
		body, err = c.syndication(ctx, latest)
		if errors.Is(err, errMissing) {
			return c.missing(ctx, handle, latest, probeID)
		}
		if err != nil {
			return Observation{}, fmt.Errorf("post %s, latest edit %s: %w", id, latest, err)
		}
		if obs, ok, err := c.tombstone(ctx, handle, latest, body); ok {
			return obs, err
		}
		if meta, err = parseMeta(body, handle, latest); err != nil {
			return Observation{}, err
		}
		if meta.IsStaleEdit {
			return Observation{}, fmt.Errorf("post %s: latest edit %s is stale too", id, latest)
		}
		id = latest
	}
	text, err := normalize.XPost(body)
	if errors.Is(err, normalize.ErrLongPost) {
		text, err = c.longPost(ctx, handle, id, body)
	}
	if err != nil {
		return Observation{}, fmt.Errorf("post %s: %w", id, err)
	}
	return Observation{Status: Available, PostID: id, Text: text}, nil
}

// deletedByAuthor is the tombstone X serves, with lang=en, for a post its
// author deleted. Syndication answers 200 with it, not 404.
const deletedByAuthor = "This post was deleted by the post author."

// tombstone handles a TweetTombstone answer. ok is false for any other answer.
// Only a post deleted by its author is certified, after FxTwitter confirms it;
// any other tombstone (protected account, restricted post) is an error.
func (c *Client) tombstone(ctx context.Context, handle, id string, body []byte) (obs Observation, ok bool, err error) {
	var t struct {
		Typename  string `json:"__typename"`
		Tombstone struct {
			Text struct {
				Text string `json:"text"`
			} `json:"text"`
		} `json:"tombstone"`
	}
	if json.Unmarshal(body, &t) != nil || t.Typename != "TweetTombstone" {
		return Observation{}, false, nil
	}
	if !strings.HasPrefix(t.Tombstone.Text.Text, deletedByAuthor) {
		return Observation{}, true, fmt.Errorf("post %s: %w: %q", id, normalize.ErrNotPublicPost, t.Tombstone.Text.Text)
	}
	gone, err := c.fxNotFound(ctx, handle, id)
	if err != nil {
		return Observation{}, true, fmt.Errorf("post %s: %w", id, err)
	}
	if !gone {
		return Observation{}, true, fmt.Errorf("post %s: tombstone says deleted but FxTwitter still has it", id)
	}
	return Observation{Status: Deleted, PostID: id}, true, nil
}

// missing handles a post that answers 404 on syndication. A post can be
// hidden from syndication without being deleted, so a deletion also needs
// FxTwitter to answer NOT_FOUND and another post of the account to answer.
func (c *Client) missing(ctx context.Context, handle, id, probeID string) (Observation, error) {
	if probeID == "" || probeID == id {
		return Observation{}, fmt.Errorf("post %s answers 404 and there is no other post to tell a deletion from an unavailable account", id)
	}
	body, err := c.syndication(ctx, probeID)
	if errors.Is(err, errMissing) {
		return Observation{Status: AccountUnavailable, PostID: id}, nil
	}
	if err != nil {
		return Observation{}, fmt.Errorf("probe %s: %w", probeID, err)
	}
	if _, err := parseMeta(body, handle, probeID); err != nil {
		return Observation{}, fmt.Errorf("probe %s: %w", probeID, err)
	}
	gone, err := c.fxNotFound(ctx, handle, id)
	if err != nil {
		return Observation{}, fmt.Errorf("post %s: %w", id, err)
	}
	if !gone {
		return Observation{}, fmt.Errorf("post %s answers 404 on syndication but FxTwitter still has it", id)
	}
	return Observation{Status: Deleted, PostID: id}, nil
}

// fxNotFound reports whether FxTwitter explicitly answers NOT_FOUND for a post.
func (c *Client) fxNotFound(ctx context.Context, handle, id string) (bool, error) {
	var last error
	for i := 0; i < c.FxTries; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(c.FxPause):
			}
		}
		body, err := c.get(ctx, c.FxTwitterURL+"/"+handle+"/status/"+id)
		var answer struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Tweet   *struct {
				ID string `json:"id"`
			} `json:"tweet"`
		}
		switch {
		case errors.Is(err, errMissing):
		case err != nil:
			last = err
			continue
		}
		if err := json.Unmarshal(body, &answer); err != nil {
			last = fmt.Errorf("fxtwitter: %w", err)
			continue
		}
		switch {
		case answer.Code == http.StatusNotFound && answer.Message == "NOT_FOUND" && answer.Tweet == nil:
			return true, nil
		case answer.Code == http.StatusOK && answer.Tweet != nil && answer.Tweet.ID == id:
			return false, nil
		}
		last = fmt.Errorf("fxtwitter: unexpected answer code %d, message %q", answer.Code, answer.Message)
	}
	return false, fmt.Errorf("fxtwitter: %w", last)
}

func (c *Client) longPost(ctx context.Context, handle, id string, synd []byte) (string, error) {
	var last error
	for i := 0; i < c.FxTries; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(c.FxPause):
			}
		}
		fx, err := c.get(ctx, c.FxTwitterURL+"/"+handle+"/status/"+id)
		if err != nil {
			last = err
			continue
		}
		return normalize.XLongPost(synd, fx)
	}
	return "", fmt.Errorf("fxtwitter: %w", last)
}

type meta struct {
	Typename    string `json:"__typename"`
	ID          string `json:"id_str"`
	IsStaleEdit bool   `json:"isStaleEdit"`
	User        struct {
		ScreenName string `json:"screen_name"`
	} `json:"user"`
	EditControl struct {
		EditTweetIDs []string `json:"edit_tweet_ids"`
		Initial      *struct {
			EditTweetIDs []string `json:"edit_tweet_ids"`
		} `json:"edit_control_initial"`
	} `json:"edit_control"`
}

func (m meta) latestEdit() string {
	ids := m.EditControl.EditTweetIDs
	if m.EditControl.Initial != nil && len(m.EditControl.Initial.EditTweetIDs) > len(ids) {
		ids = m.EditControl.Initial.EditTweetIDs
	}
	if len(ids) == 0 {
		return ""
	}
	return ids[len(ids)-1]
}

func parseMeta(body []byte, handle, id string) (meta, error) {
	var m meta
	if err := json.Unmarshal(body, &m); err != nil {
		return m, fmt.Errorf("post %s: %w", id, err)
	}
	if m.Typename != "Tweet" {
		return m, fmt.Errorf("post %s: %w: %q", id, normalize.ErrNotPublicPost, m.Typename)
	}
	if m.ID != id {
		return m, fmt.Errorf("post %s: answer is for post %s", id, m.ID)
	}
	if !strings.EqualFold(m.User.ScreenName, handle) {
		return m, fmt.Errorf("post %s: author is @%s, not @%s", id, m.User.ScreenName, handle)
	}
	return m, nil
}

func (c *Client) syndication(ctx context.Context, id string) ([]byte, error) {
	if _, err := strconv.ParseUint(id, 10, 64); err != nil {
		return nil, fmt.Errorf("post id %q: %w", id, err)
	}
	return c.get(ctx, c.SyndicationURL+"/tweet-result?id="+id+"&lang=en&token="+Token(id))
}

func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return body, errMissing
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return body, nil
}

// Token is the token the X embed sends with a syndication request.
func Token(id string) string {
	n, _ := strconv.ParseFloat(id, 64)
	ip, fp := math.Modf(n / 1e15 * math.Pi)
	out := strconv.FormatInt(int64(ip), 36)
	for i := 0; i < 10 && fp > 0; i++ {
		fp *= 36
		d, f := math.Modf(fp)
		out += strconv.FormatInt(int64(d), 36)
		fp = f
	}
	return strings.ReplaceAll(out, "0", "")
}

// Checks after the first receipt, relative to the post time.
var checkDelays = []time.Duration{time.Hour, 6 * time.Hour, 24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour}

// PostTime is the time encoded in an X post id (a snowflake).
func PostTime(id string) (time.Time, error) {
	n, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("post id %q: %w", id, err)
	}
	return time.UnixMilli(int64(n>>22) + 1288834974657).UTC(), nil
}

// Schedule returns the windowStart of every check after discovery of a post:
// when its one-hour edit window closes, then +6 h, +24 h, +7 days and +30 days.
// It depends only on the id of the tracked post, so every witness computes the
// same windows whenever it discovered the post and whatever edits it saw.
// Each check uses the first window that starts at or after its time.
func Schedule(postID string, window int64) ([]int64, error) {
	created, err := PostTime(postID)
	if err != nil {
		return nil, err
	}
	out := make([]int64, 0, len(checkDelays))
	for _, d := range checkDelays {
		out = append(out, ceilWindow(created.Add(d).UnixMilli(), window*1000)/1000)
	}
	return out, nil
}

func ceilWindow(t, window int64) int64 {
	w := t / window * window
	if w < t {
		w += window
	}
	return w
}
