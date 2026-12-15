package ipfs

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Test vector of docs/CONTRACT.md.
const (
	vectorText = "Nous ne relèverons pas la TVA en 2027."
	vectorCID  = "bafkreibp6ujlnqzbetcb3stvqag7hmnsf3m255hyeu6yoayoumxfiw3veq"
)

func TestCID(t *testing.T) {
	if got := CID(sha256.Sum256([]byte(vectorText))); got != vectorCID {
		t.Fatalf("CID = %s, want %s", got, vectorCID)
	}
	h, err := ParseCID(vectorCID)
	if err != nil || h != sha256.Sum256([]byte(vectorText)) {
		t.Fatalf("ParseCID: %x, %v", h, err)
	}
	for _, bad := range []string{
		"",
		"QmT78zSuBmuS4z925WZfrqQ1qHaJ56DQaTfyMUF7F8ff5o",
		"bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi",
		strings.ToUpper(vectorCID),
		vectorCID[:len(vectorCID)-1],
		vectorCID + "a",
	} {
		if _, err := ParseCID(bad); err == nil {
			t.Errorf("ParseCID(%q) accepted", bad)
		}
	}
}

type fakeKubo struct {
	key    string
	status int
	got    []byte
}

func (k *fakeKubo) server(t *testing.T) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != http.MethodPost || r.URL.Path != "/api/v0/block/put" ||
			q.Get("cid-codec") != "raw" || q.Get("mhtype") != "sha2-256" || q.Get("mhlen") != "32" || q.Get("pin") != "true" {
			http.Error(w, "unexpected request "+r.URL.String(), http.StatusBadRequest)
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		k.got, _ = io.ReadAll(f)
		if k.status != 0 {
			http.Error(w, "node error", k.status)
			return
		}
		key := k.key
		if key == "" {
			key = CID(sha256.Sum256(k.got))
		}
		json.NewEncoder(w).Encode(map[string]any{"Key": key, "Size": len(k.got)})
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, "")
}

func TestPut(t *testing.T) {
	k := &fakeKubo{}
	cid, err := k.server(t).Put(context.Background(), []byte(vectorText))
	if err != nil || cid != vectorCID || string(k.got) != vectorText {
		t.Fatalf("Put = %s, %v (node got %q)", cid, err, k.got)
	}
	for name, k := range map[string]*fakeKubo{
		"other CID":  {key: "bafkreie5737gdxlw5i64vzichcalba3z2v5n6icifvx5xytvske7mr3hpm"},
		"node error": {status: http.StatusInternalServerError},
	} {
		if cid, err := k.server(t).Put(context.Background(), []byte(vectorText)); err == nil {
			t.Errorf("%s: got %s, want an error", name, cid)
		}
	}
	if _, err := (&fakeKubo{}).server(t).Put(context.Background(), make([]byte, MaxText+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("text over MaxText: %v", err)
	}
}

func TestGet(t *testing.T) {
	big := make([]byte, MaxText+1)
	bigCID := CID(sha256.Sum256(big))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("format") != "raw" || r.Header.Get("Accept") != "application/vnd.ipld.raw" {
			http.Error(w, "not a raw block request", http.StatusBadRequest)
			return
		}
		switch strings.TrimPrefix(r.URL.Path, "/ipfs/") {
		case vectorCID:
			w.Write([]byte(vectorText))
		case bigCID:
			w.Write(big)
		case CID(sha256.Sum256([]byte("original"))):
			w.Write([]byte("tampered"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := NewClient("", srv.URL)
	text, err := c.Get(context.Background(), vectorCID)
	if err != nil || string(text) != vectorText {
		t.Fatalf("Get = %q, %v", text, err)
	}
	if text, err := c.Get(context.Background(), CID(sha256.Sum256([]byte("original")))); err == nil {
		t.Errorf("tampered content accepted: %q", text)
	}
	if _, err := c.Get(context.Background(), bigCID); !errors.Is(err, ErrTooLarge) {
		t.Errorf("text over MaxText with a matching CID: %v", err)
	}
	if _, err := c.Get(context.Background(), CID(sha256.Sum256([]byte("missing")))); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing block: %v", err)
	}
	if _, err := c.Get(context.Background(), "QmT78zSuBmuS4z925WZfrqQ1qHaJ56DQaTfyMUF7F8ff5o"); err == nil {
		t.Error("CIDv0 accepted")
	}
}
