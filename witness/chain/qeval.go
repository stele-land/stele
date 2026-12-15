// Package chain reads the Stele realm state from a gno.land RPC node.
package chain

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	RPC  string
	HTTP *http.Client
}

func NewClient(rpc string) *Client {
	return &Client{RPC: rpc, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// QEval evaluates a read-only expression in a realm and returns the raw result,
// such as ("hello" string).
func (c *Client) QEval(ctx context.Context, pkgPath, expr string) (string, error) {
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "abci_query",
		"params": map[string]string{
			"path": "vm/qeval",
			"data": base64.StdEncoding.EncodeToString([]byte(pkgPath + "." + expr)),
		},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.RPC, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("qeval %s: HTTP %d", expr, resp.StatusCode)
	}
	var out struct {
		Error  json.RawMessage `json:"error"`
		Result struct {
			Response struct {
				ResponseBase struct {
					Error *struct {
						Value string `json:"value"`
					} `json:"Error"`
					Data []byte `json:"Data"`
				} `json:"ResponseBase"`
			} `json:"response"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("qeval %s: %w", expr, err)
	}
	if len(out.Error) > 0 && string(out.Error) != "null" {
		return "", fmt.Errorf("qeval %s: %s", expr, out.Error)
	}
	if e := out.Result.Response.ResponseBase.Error; e != nil {
		return "", fmt.Errorf("qeval %s: %s", expr, firstLine(e.Value))
	}
	return string(out.Result.Response.ResponseBase.Data), nil
}

// QEvalString evaluates an expression that returns a single string.
func (c *Client) QEvalString(ctx context.Context, pkgPath, expr string) (string, error) {
	raw, err := c.QEval(ctx, pkgPath, expr)
	if err != nil {
		return "", err
	}
	quoted, ok := strings.CutPrefix(raw, "(")
	if ok {
		quoted, ok = strings.CutSuffix(quoted, " string)")
	}
	if !ok {
		return "", fmt.Errorf("qeval %s: not a string: %.80s", expr, raw)
	}
	return strconv.Unquote(quoted)
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

type Capture struct {
	ID              uint64
	Kind            string
	EveryMinutes    int
	StartWindow     int64
	LastWindow      int64
	LastStatus      uint8
	LastNormVersion string
	LastTextHash    *[32]byte
	URL             string
}

var kinds = map[string]bool{"once": true, "page": true, "post": true}

// ParseCaptures parses the output of the realm's Captures function.
func ParseCaptures(text string) ([]Capture, error) {
	var out []Capture
	for n, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, " ")
		if len(f) != 9 {
			return nil, fmt.Errorf("line %d: %d fields, want 9", n+1, len(f))
		}
		var c Capture
		var err error
		if c.ID, err = strconv.ParseUint(f[0], 10, 64); err != nil {
			return nil, fmt.Errorf("line %d: id: %w", n+1, err)
		}
		if c.Kind = f[1]; !kinds[c.Kind] {
			return nil, fmt.Errorf("line %d: unknown kind %q", n+1, c.Kind)
		}
		if c.EveryMinutes, err = strconv.Atoi(f[2]); err != nil {
			return nil, fmt.Errorf("line %d: everyMinutes: %w", n+1, err)
		}
		if c.StartWindow, err = strconv.ParseInt(f[3], 10, 64); err != nil {
			return nil, fmt.Errorf("line %d: startWindow: %w", n+1, err)
		}
		if c.LastWindow, err = strconv.ParseInt(f[4], 10, 64); err != nil {
			return nil, fmt.Errorf("line %d: lastWindow: %w", n+1, err)
		}
		st, err := strconv.ParseUint(f[5], 10, 8)
		if err != nil {
			return nil, fmt.Errorf("line %d: lastStatus: %w", n+1, err)
		}
		c.LastStatus = uint8(st)
		// lastWindow says whether there is a receipt. Without one, the
		// other fields are placeholders; with one, they are read as they
		// are, so a certified normVersion is never mistaken for "-".
		if c.LastWindow == 0 {
			if c.LastStatus != 0 || f[6] != "-" || f[7] != "-" {
				return nil, fmt.Errorf("line %d: last receipt fields set without a receipt", n+1)
			}
		} else {
			if c.LastStatus == 0 {
				return nil, fmt.Errorf("line %d: lastStatus 0 for a certified receipt", n+1)
			}
			c.LastNormVersion = f[6]
			b, err := hex.DecodeString(f[7])
			if err != nil || len(b) != 32 {
				return nil, fmt.Errorf("line %d: lastTextHash %q", n+1, f[7])
			}
			c.LastTextHash = (*[32]byte)(b)
		}
		if c.URL = f[8]; c.URL == "" {
			return nil, fmt.Errorf("line %d: empty url", n+1)
		}
		if len(out) > 0 && c.ID <= out[len(out)-1].ID {
			return nil, fmt.Errorf("line %d: id %d not after %d", n+1, c.ID, out[len(out)-1].ID)
		}
		out = append(out, c)
	}
	return out, nil
}

const PageSize = 100

// Captures reads every capture of the realm, one page at a time.
func (c *Client) Captures(ctx context.Context, pkgPath string) ([]Capture, error) {
	var all []Capture
	var after uint64
	for {
		text, err := c.QEvalString(ctx, pkgPath, fmt.Sprintf("Captures(%d, %d)", after, PageSize))
		if err != nil {
			return nil, err
		}
		page, err := ParseCaptures(text)
		if err != nil {
			return nil, fmt.Errorf("Captures after %d: %w", after, err)
		}
		if len(page) > 0 && page[0].ID <= after {
			return nil, fmt.Errorf("Captures after %d: returned id %d", after, page[0].ID)
		}
		all = append(all, page...)
		if len(page) < PageSize {
			return all, nil
		}
		after = page[len(page)-1].ID
	}
}
