// Package ipfs stores and reads the normalized text of a receipt as a single
// raw IPFS block, whose CID derives from the text hash (docs/CONTRACT.md).
package ipfs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MaxText is the largest text stored on IPFS. Up to this size, a single raw
// block gives the same CID as `ipfs add --cid-version 1 --raw-leaves
// --chunker size-1048576`. A larger text keeps only its hash on chain.
const MaxText = 1 << 20

// CIDv1, raw codec, sha2-256 multihash of 32 bytes.
var prefix = []byte{0x01, 0x55, 0x12, 0x20}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// CID returns the CID of the raw block whose sha256 is hash.
func CID(hash [32]byte) string {
	return "b" + strings.ToLower(b32.EncodeToString(append(append([]byte{}, prefix...), hash[:]...)))
}

// ParseCID returns the hash of a CID made by CID. Any other CID is rejected.
func ParseCID(cid string) ([32]byte, error) {
	var h [32]byte
	if !strings.HasPrefix(cid, "b") {
		return h, fmt.Errorf("cid %q: not base32", cid)
	}
	raw, err := b32.DecodeString(strings.ToUpper(cid[1:]))
	if err != nil || len(raw) != len(prefix)+32 || !bytes.Equal(raw[:len(prefix)], prefix) || CID([32]byte(raw[len(prefix):])) != cid {
		return h, fmt.Errorf("cid %q: not a raw sha2-256 CIDv1", cid)
	}
	return [32]byte(raw[len(prefix):]), nil
}

type Client struct {
	HTTP *http.Client
	// API is the RPC address of a Kubo node, such as http://127.0.0.1:5001.
	API string
	// Gateway is a trustless gateway, such as https://ipfs.io.
	Gateway string
}

func NewClient(api, gateway string) *Client {
	return &Client{HTTP: &http.Client{Timeout: 60 * time.Second}, API: api, Gateway: gateway}
}

var ErrTooLarge = fmt.Errorf("text larger than %d bytes", MaxText)

// Put stores text as a pinned raw block and returns its CID, after checking
// that the node computed the CID the contract expects.
func (c *Client) Put(ctx context.Context, text []byte) (string, error) {
	if len(text) > MaxText {
		return "", ErrTooLarge
	}
	want := CID(sha256.Sum256(text))
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "text")
	if err != nil {
		return "", err
	}
	part.Write(text)
	if err := mw.Close(); err != nil {
		return "", err
	}
	q := url.Values{"cid-codec": {"raw"}, "mhtype": {"sha2-256"}, "mhlen": {"32"}, "pin": {"true"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(c.API, "/")+"/api/v0/block/put?"+q.Encode(), &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("block/put: http %d: %s", resp.StatusCode, bytes.TrimSpace(answer))
	}
	var out struct{ Key string }
	if err := json.Unmarshal(answer, &out); err != nil {
		return "", fmt.Errorf("block/put: %w", err)
	}
	if out.Key != want {
		return "", fmt.Errorf("block/put: node returned %s, want %s", out.Key, want)
	}
	return want, nil
}

var ErrNotFound = errors.New("block not found")

// Get reads the text of cid from the gateway and checks it against the hash
// in the CID, so the gateway does not need to be trusted.
func (c *Client) Get(ctx context.Context, cid string) ([]byte, error) {
	hash, err := ParseCID(cid)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(c.Gateway, "/")+"/ipfs/"+cid+"?format=raw", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.ipld.raw")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, fmt.Errorf("%s: %w", cid, ErrNotFound)
	default:
		return nil, fmt.Errorf("%s: http %d", cid, resp.StatusCode)
	}
	text, err := io.ReadAll(io.LimitReader(resp.Body, MaxText+1))
	if err != nil {
		return nil, err
	}
	if len(text) > MaxText {
		return nil, fmt.Errorf("%s: %w", cid, ErrTooLarge)
	}
	if sha256.Sum256(text) != hash {
		return nil, fmt.Errorf("%s: gateway returned other content", cid)
	}
	return text, nil
}
