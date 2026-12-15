package chain

import (
	"context"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// Receipt status values (docs/CONTRACT.md).
const (
	StatusAvailable          uint8 = 1
	StatusDeleted            uint8 = 2
	StatusAccountUnavailable uint8 = 3
)

type Attestation struct {
	PubKey    [32]byte
	Signature [64]byte
}

// Receipt is one line of Receipts: a certified receipt as the realm stores it.
type Receipt struct {
	WindowStart  int64
	Status       uint8
	NormVersion  string
	TextHash     [32]byte
	TextOnChain  bool
	Attestations []Attestation
}

// ParseReceipts parses the output of Receipts and rejects anything the
// contract does not allow, so a reader never checks a malformed receipt.
func ParseReceipts(text string) ([]Receipt, error) {
	var out []Receipt
	for n, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if line == "" && n == 0 {
			break
		}
		f := strings.Split(line, " ")
		if len(f) != 6 {
			return nil, fmt.Errorf("line %d: %d fields, want 6", n+1, len(f))
		}
		var r Receipt
		var err error
		if r.WindowStart, err = strconv.ParseInt(f[0], 10, 64); err != nil {
			return nil, fmt.Errorf("line %d: windowStart: %w", n+1, err)
		}
		if len(out) > 0 && r.WindowStart <= out[len(out)-1].WindowStart {
			return nil, fmt.Errorf("line %d: window %d not after %d", n+1, r.WindowStart, out[len(out)-1].WindowStart)
		}
		st, err := strconv.ParseUint(f[1], 10, 8)
		if err != nil || st < 1 || st > 3 {
			return nil, fmt.Errorf("line %d: status %q", n+1, f[1])
		}
		r.Status = uint8(st)
		r.NormVersion = f[2]
		h, err := hex.DecodeString(f[3])
		if err != nil || len(h) != 32 {
			return nil, fmt.Errorf("line %d: textHash %q", n+1, f[3])
		}
		r.TextHash = [32]byte(h)
		switch f[4] {
		case "1":
			r.TextOnChain = true
		case "0":
		default:
			return nil, fmt.Errorf("line %d: textOnChain %q", n+1, f[4])
		}
		if (r.Status == StatusAvailable) == (r.TextHash == [32]byte{}) || (r.Status != StatusAvailable && r.TextOnChain) {
			return nil, fmt.Errorf("line %d: status %d does not match its text", n+1, r.Status)
		}
		if r.Attestations, err = parseAttestations(f[5]); err != nil {
			return nil, fmt.Errorf("line %d: %w", n+1, err)
		}
		out = append(out, r)
	}
	return out, nil
}

func parseAttestations(s string) ([]Attestation, error) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) == 0 || len(b)%96 != 0 {
		return nil, fmt.Errorf("attestations: not a list of 96-byte blocks")
	}
	seen := map[[32]byte]bool{}
	var out []Attestation
	for i := 0; i < len(b); i += 96 {
		a := Attestation{PubKey: [32]byte(b[i : i+32]), Signature: [64]byte(b[i+32 : i+96])}
		if seen[a.PubKey] {
			return nil, fmt.Errorf("attestations: witness %x signed twice", a.PubKey)
		}
		seen[a.PubKey] = true
		out = append(out, a)
	}
	return out, nil
}

// Receipts reads every certified receipt of a capture, page by page.
func (c *Client) Receipts(ctx context.Context, pkgPath string, captureID uint64) ([]Receipt, error) {
	var all []Receipt
	var after int64
	for {
		text, err := c.QEvalString(ctx, pkgPath, fmt.Sprintf("Receipts(%d, %d, %d)", captureID, after, PageSize))
		if err != nil {
			return nil, err
		}
		page, err := ParseReceipts(text)
		if err != nil {
			return nil, fmt.Errorf("Receipts of %d after %d: %w", captureID, after, err)
		}
		if len(page) > 0 && page[0].WindowStart <= after {
			return nil, fmt.Errorf("Receipts of %d after %d: returned window %d", captureID, after, page[0].WindowStart)
		}
		all = append(all, page...)
		if len(page) < PageSize {
			return all, nil
		}
		after = page[len(page)-1].WindowStart
	}
}

// ReceiptText reads the text of a receipt stored on chain.
func (c *Client) ReceiptText(ctx context.Context, pkgPath string, captureID uint64, windowStart int64) (string, error) {
	return c.QEvalString(ctx, pkgPath, fmt.Sprintf("ReceiptText(%d, %d)", captureID, windowStart))
}
