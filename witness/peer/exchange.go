// Package peer exchanges locally signed receipt attestations over HTTP.
package peer

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/stele-land/stele/witness/attest"
)

// Exchange serves its own signatures and fetches candidate signatures from peers.
// The caller mounts its handler and assigns Collect to the check runner.
type Exchange struct {
	chainID, realmPath string
	peers              []string
	client             *http.Client
	retention          time.Duration

	mu     sync.Mutex
	blocks map[[32]byte]published
}

type published struct {
	block   [attest.AttestationSize]byte
	expires time.Time
}

// New takes peer base URLs and uses /attestations/ relative to each base,
// and the duration to retain a locally published block (at least two windows).
func New(chainID, realmPath string, endpoints []string, retention time.Duration) *Exchange {
	return &Exchange{
		chainID: chainID, realmPath: realmPath, peers: append([]string(nil), endpoints...),
		client: &http.Client{Timeout: 3 * time.Second}, retention: retention,
		blocks: make(map[[32]byte]published),
	}
}

// Collect makes local available before polling peers. An offline peer, a
// missing observation, or a malformed response supplies no candidate block.
func (e *Exchange) Collect(ctx context.Context, receipt attest.Receipt, local [attest.AttestationSize]byte) ([][attest.AttestationSize]byte, error) {
	digest, err := attest.Digest(e.chainID, e.realmPath, receipt.CaptureID,
		receipt.WindowStart, receipt.Status, receipt.NormVersion, receipt.TextHash)
	if err != nil {
		return nil, err
	}
	if !attest.Verify([32]byte(local[:32]), digest, [64]byte(local[32:])) {
		return nil, fmt.Errorf("local attestation does not match the exchange digest")
	}
	e.publish(digest, local, time.Now())

	path := "/attestations/" + hex.EncodeToString(digest[:])
	blocks := make([][attest.AttestationSize]byte, len(e.peers))
	var requests sync.WaitGroup
	for i, peer := range e.peers {
		requests.Go(func() {
			blocks[i] = e.fetch(ctx, strings.TrimRight(peer, "/")+path)
		})
	}
	requests.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	valid := blocks[:0]
	for _, block := range blocks {
		if block != ([attest.AttestationSize]byte{}) {
			valid = append(valid, block)
		}
	}
	return valid, nil
}

func (e *Exchange) publish(digest [32]byte, block [attest.AttestationSize]byte, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for key, entry := range e.blocks {
		if !now.Before(entry.expires) {
			delete(e.blocks, key)
		}
	}
	e.blocks[digest] = published{block: block, expires: now.Add(e.retention)}
}

func (e *Exchange) fetch(ctx context.Context, url string) [attest.AttestationSize]byte {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return [attest.AttestationSize]byte{}
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return [attest.AttestationSize]byte{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return [attest.AttestationSize]byte{}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, attest.AttestationSize+1))
	if err != nil || len(body) != attest.AttestationSize {
		return [attest.AttestationSize]byte{}
	}
	return [attest.AttestationSize]byte(body)
}

// Handler serves GET /attestations/{digest}. Only locally published blocks
// are returned, and incoming HTTP requests cannot trigger signing.
func (e *Exchange) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /attestations/{digest}", e.serve)
	return mux
}

func (e *Exchange) serve(w http.ResponseWriter, r *http.Request) {
	encoded := r.PathValue("digest")
	var digest [32]byte
	if len(encoded) != hex.EncodedLen(len(digest)) {
		http.NotFound(w, r)
		return
	}
	if _, err := hex.Decode(digest[:], []byte(encoded)); err != nil {
		http.NotFound(w, r)
		return
	}
	e.mu.Lock()
	entry, exists := e.blocks[digest]
	e.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	if !exists || !time.Now().Before(entry.expires) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(entry.block[:])
}
