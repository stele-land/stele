package xpost

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func post(id, author, text string, extra string) string {
	return fmt.Sprintf(`{"__typename":"Tweet","id_str":%q,"text":%q,"created_at":"2026-12-15T01:00:00.000Z",
"user":{"screen_name":%q},"edit_control":{"edit_tweet_ids":[%q],"editable_until_msecs":"1797303600000"}%s}`, id, text, author, id, extra)
}

type fakeX struct {
	synd     map[string]string
	status   map[string]int
	fx       map[string]string
	fxStatus map[string]int
	fxFails  int
	fxCalls  int
}

func (f *fakeX) server(t *testing.T) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tweet-result" {
			id := r.URL.Query().Get("id")
			if r.URL.Query().Get("token") != Token(id) {
				t.Errorf("post %s: wrong token", id)
			}
			if code, ok := f.status[id]; ok {
				w.WriteHeader(code)
				return
			}
			body, ok := f.synd[id]
			if !ok {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, body)
			return
		}
		f.fxCalls++
		if f.fxCalls <= f.fxFails {
			http.Error(w, "busy", http.StatusInternalServerError)
			return
		}
		if code, ok := f.fxStatus[r.URL.Path]; ok {
			w.WriteHeader(code)
		}
		body, ok := f.fx[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return &Client{HTTP: srv.Client(), SyndicationURL: srv.URL, FxTwitterURL: srv.URL, FxTries: 3}
}

const fxNotFound = `{"code":404,"message":"NOT_FOUND","tweet":null}`

func fxFound(id string) string {
	return `{"code":200,"message":"OK","tweet":{"id":"` + id + `","author":{"screen_name":"agency"}}}`
}

func TestObserveAvailable(t *testing.T) {
	x := &fakeX{synd: map[string]string{"10": post("10", "Agency", "Hello &amp; welcome", "")}}
	obs, err := x.server(t).Observe(context.Background(), "agency", "10", "")
	if err != nil {
		t.Fatal(err)
	}
	if obs.Status != Available || obs.PostID != "10" || obs.Text != "@Agency Hello & welcome" {
		t.Fatalf("obs = %+v", obs)
	}
}

func TestObserveFollowsEdits(t *testing.T) {
	stale := `{"__typename":"Tweet","id_str":"10","isStaleEdit":true,"text":"Old text","created_at":"2026-12-15T01:00:00.000Z",
"user":{"screen_name":"agency"},"edit_control":{"edit_tweet_ids":["10","12"],"editable_until_msecs":"1797303600000"}}`
	latest := `{"__typename":"Tweet","id_str":"12","isEdited":true,"text":"New text","created_at":"2026-12-15T01:05:00.000Z",
"user":{"screen_name":"agency"},"edit_control":{"initial_tweet_id":"10","edit_tweet_ids":["10","12"],"editable_until_msecs":"1797303600000"}}`
	x := &fakeX{synd: map[string]string{"10": stale, "12": latest}}
	obs, err := x.server(t).Observe(context.Background(), "agency", "10", "")
	if err != nil {
		t.Fatal(err)
	}
	if obs.PostID != "12" || obs.Text != "@agency New text" {
		t.Fatalf("obs = %+v", obs)
	}
}

func TestObserveLongPost(t *testing.T) {
	synd := post("20", "chain", "Upgrade tonight. Nodes halt at block 100 and rest", `,"note_tweet":{"id":"n"}`)
	fx := `{"code":200,"tweet":{"id":"20","author":{"screen_name":"chain"},"raw_text":{"text":"Upgrade tonight. Nodes halt at block 100 and restart on v2.","facets":[]}}}`
	x := &fakeX{synd: map[string]string{"20": synd}, fx: map[string]string{"/chain/status/20": fx}, fxFails: 2}
	obs, err := x.server(t).Observe(context.Background(), "chain", "20", "")
	if err != nil {
		t.Fatal(err)
	}
	if obs.Text != "@chain Upgrade tonight. Nodes halt at block 100 and restart on v2." || x.fxCalls != 3 {
		t.Fatalf("obs = %+v after %d calls", obs, x.fxCalls)
	}
	x = &fakeX{synd: map[string]string{"20": synd}, fx: map[string]string{"/chain/status/20": fx}, fxFails: 3}
	if _, err := x.server(t).Observe(context.Background(), "chain", "20", ""); err == nil {
		t.Fatal("FxTwitter down: want an error, not a truncated text")
	}
}

func TestObserveMissing(t *testing.T) {
	x := &fakeX{
		synd:     map[string]string{"11": post("11", "agency", "Still here", "")},
		fx:       map[string]string{"/agency/status/10": fxNotFound},
		fxStatus: map[string]int{"/agency/status/10": http.StatusNotFound},
	}
	c := x.server(t)
	obs, err := c.Observe(context.Background(), "agency", "10", "11")
	if err != nil || obs.Status != Deleted || obs.PostID != "10" {
		t.Fatalf("deleted: %+v, %v", obs, err)
	}
	obs, err = c.Observe(context.Background(), "agency", "10", "13")
	if err != nil || obs.Status != AccountUnavailable {
		t.Fatalf("account unavailable: %+v, %v", obs, err)
	}
	if _, err := c.Observe(context.Background(), "agency", "10", ""); err == nil {
		t.Error("404 without a probe: want an error")
	}
	if _, err := c.Observe(context.Background(), "other", "10", "11"); err == nil {
		t.Error("probe from another account: want an error")
	}
}

func TestDeletionNeedsFxTwitter(t *testing.T) {
	synd := map[string]string{"11": post("11", "agency", "Still here", "")}
	hidden := &fakeX{synd: synd, fx: map[string]string{"/agency/status/10": fxFound("10")}}
	if obs, err := hidden.server(t).Observe(context.Background(), "agency", "10", "11"); err == nil {
		t.Errorf("FxTwitter still has the post: got %+v, want an error", obs)
	}
	down := &fakeX{synd: synd, fxFails: 99}
	if obs, err := down.server(t).Observe(context.Background(), "agency", "10", "11"); err == nil {
		t.Errorf("FxTwitter down: got %+v, want an error", obs)
	}
	for name, body := range map[string]string{
		"no message":         `{"code":404}`,
		"unexpected message": `{"code":404,"message":"PRIVATE_TWEET","tweet":null}`,
	} {
		x := &fakeX{
			synd:     synd,
			fx:       map[string]string{"/agency/status/10": body},
			fxStatus: map[string]int{"/agency/status/10": http.StatusNotFound},
		}
		if obs, err := x.server(t).Observe(context.Background(), "agency", "10", "11"); err == nil {
			t.Errorf("FxTwitter 404 with %s: got %+v, want an error", name, obs)
		}
	}
	garbage := &fakeX{synd: synd, fx: map[string]string{"/agency/status/10": `<html>`}}
	if obs, err := garbage.server(t).Observe(context.Background(), "agency", "10", "11"); err == nil {
		t.Errorf("FxTwitter not JSON: got %+v, want an error", obs)
	}
}

func TestEditedThenDeleted(t *testing.T) {
	stale := `{"__typename":"Tweet","id_str":"10","isStaleEdit":true,"text":"Old text",
"user":{"screen_name":"agency"},"edit_control":{"edit_tweet_ids":["10","12"]}}`
	x := &fakeX{
		synd:     map[string]string{"10": stale, "11": post("11", "agency", "Still here", "")},
		fx:       map[string]string{"/agency/status/12": fxNotFound},
		fxStatus: map[string]int{"/agency/status/12": http.StatusNotFound},
	}
	obs, err := x.server(t).Observe(context.Background(), "agency", "10", "11")
	if err != nil || obs.Status != Deleted || obs.PostID != "12" {
		t.Fatalf("obs = %+v, %v", obs, err)
	}
}

// The answer X served for a post BFMTV deleted during the T09 runs.
const deletedTombstone = `{"__typename":"TweetTombstone","tombstone":{"text":{"entities":[{"from_index":42,"ref":{"__typename":"TimelineUrl","url":"https://help.x.com/rules-and-policies/notices-on-x","url_type":"ExternalUrl"},"to_index":52}],"rtl":false,"text":"This post was deleted by the post author. Learn more"}}}`

func TestObserveDeletedByAuthor(t *testing.T) {
	x := &fakeX{
		synd:     map[string]string{"10": deletedTombstone},
		fx:       map[string]string{"/agency/status/10": fxNotFound},
		fxStatus: map[string]int{"/agency/status/10": http.StatusNotFound},
	}
	obs, err := x.server(t).Observe(context.Background(), "agency", "10", "")
	if err != nil || obs.Status != Deleted || obs.PostID != "10" {
		t.Fatalf("obs = %+v, %v", obs, err)
	}

	stale := `{"__typename":"Tweet","id_str":"10","isStaleEdit":true,"text":"Old text",
"user":{"screen_name":"agency"},"edit_control":{"edit_tweet_ids":["10","12"]}}`
	x = &fakeX{
		synd:     map[string]string{"10": stale, "12": deletedTombstone},
		fx:       map[string]string{"/agency/status/12": fxNotFound},
		fxStatus: map[string]int{"/agency/status/12": http.StatusNotFound},
	}
	obs, err = x.server(t).Observe(context.Background(), "agency", "10", "")
	if err != nil || obs.Status != Deleted || obs.PostID != "12" {
		t.Fatalf("edited then deleted: %+v, %v", obs, err)
	}

	still := &fakeX{synd: map[string]string{"10": deletedTombstone}, fx: map[string]string{"/agency/status/10": fxFound("10")}}
	if obs, err := still.server(t).Observe(context.Background(), "agency", "10", ""); err == nil {
		t.Errorf("FxTwitter still has the post: got %+v, want an error", obs)
	}
	down := &fakeX{synd: map[string]string{"10": deletedTombstone}, fxFails: 99}
	if obs, err := down.server(t).Observe(context.Background(), "agency", "10", ""); err == nil {
		t.Errorf("FxTwitter down: got %+v, want an error", obs)
	}
	other := &fakeX{synd: map[string]string{"10": `{"__typename":"TweetTombstone","tombstone":{"text":{"text":"You're unable to view this Post because this account owner limits who can view their Posts."}}}`}}
	if obs, err := other.server(t).Observe(context.Background(), "agency", "10", ""); err == nil {
		t.Errorf("protected account: got %+v, want an error", obs)
	}
}

func TestObserveRejects(t *testing.T) {
	x := &fakeX{
		synd: map[string]string{
			"10": post("10", "agency", "Hi", ""),
			"14": post("99", "agency", "Hi", ""),
			"15": `{"__typename":"TweetTombstone"}`,
		},
		status: map[string]int{"16": http.StatusTooManyRequests, "17": http.StatusTooManyRequests},
	}
	c := x.server(t)
	cases := []struct{ handle, id, probe string }{
		{"mallory", "10", ""},
		{"agency", "14", ""},
		{"agency", "15", ""},
		{"agency", "16", ""},
		{"agency", "18", "17"},
		{"agency", "x", ""},
	}
	for _, tc := range cases {
		if obs, err := c.Observe(context.Background(), tc.handle, tc.id, tc.probe); err == nil {
			t.Errorf("Observe(%s, %s, %s) = %+v, want an error", tc.handle, tc.id, tc.probe, obs)
		}
	}
}

func TestPostTime(t *testing.T) {
	got, err := PostTime("2132656764395122989")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 15, 1, 59, 30, 135e6, time.UTC); !got.Equal(want) {
		t.Fatalf("PostTime = %v, want %v", got, want)
	}
	if _, err := PostTime("x"); err == nil {
		t.Error("bad id accepted")
	}
}

func TestSchedule(t *testing.T) {
	got, err := Schedule("2132656764395122989", 300)
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{1797303600, 1797321600, 1797386400, 1797904800, 1799892000}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("Schedule = %v, want %v", got, want)
	}
}

func TestToken(t *testing.T) {
	for _, id := range []string{"2132656873639928129", "1"} {
		if tok := Token(id); tok == "" || strings.ContainsAny(tok, "0.") {
			t.Errorf("Token(%s) = %q", id, tok)
		}
	}
}

func TestCeilWindow(t *testing.T) {
	for in, want := range map[int64]int64{
		1797303600000: 1797303600000,
		1797303600001: 1797303900000,
		1797303899999: 1797303900000,
	} {
		if got := ceilWindow(in, 300000); got != want {
			t.Errorf("ceilWindow(%d) = %d, want %d", in, got, want)
		}
	}
}
