// Package check runs scheduled witness observations and submits matching receipts.
package check

import (
	"context"
	"fmt"
	"slices"

	"github.com/stele-land/stele/witness/attest"
	"github.com/stele-land/stele/witness/chain"
	"github.com/stele-land/stele/witness/plan"
)

// Runner processes one capture at a time. Call Run on each poll, including
// while a receipt is waiting for peers. Keep one Runner per signing key.
type Runner struct {
	Planner *plan.Planner
	Signer  *attest.Signer
	Quorum  int
	Observe func(context.Context, chain.Capture) (status uint8, normVersion, text string, err error)
	// Collect publishes the local block and returns candidate blocks for the receipt.
	Collect func(context.Context, attest.Receipt, [attest.AttestationSize]byte) ([][attest.AttestationSize]byte, error)
	// Active supplies the current committee membership for a candidate key.
	Active func(context.Context, [32]byte) (bool, error)
	// Submit returns nil after the receipt is certified.
	Submit func(context.Context, attest.Receipt, string, []byte) error

	pending map[uint64]signed
}

type signed struct {
	receipt attest.Receipt
	text    string
	block   [attest.AttestationSize]byte
}

// Run observes a due capture or retries delivery of its existing signature.
// An observation is never repeated in the same window merely because
// collection or submission failed.
func (r *Runner) Run(ctx context.Context, capture chain.Capture, now int64) error {
	if r.Planner == nil || r.Planner.Window <= 0 || r.Signer == nil ||
		r.Quorum <= 0 || r.Observe == nil || r.Collect == nil || r.Active == nil || r.Submit == nil {
		return fmt.Errorf("incomplete witness check configuration")
	}
	candidate, waiting := r.pending[capture.ID]
	if waiting {
		window := candidate.receipt.WindowStart
		if capture.LastWindow >= window || now-window >= 2*r.Planner.Window {
			delete(r.pending, capture.ID)
			waiting = false
		} else if now < window {
			return nil
		}
	}
	if !waiting {
		check, due, err := r.Planner.Due(capture, now)
		if err != nil || !due {
			return err
		}
		status, version, text, err := r.Observe(ctx, capture)
		if err != nil {
			return err
		}
		receipt := attest.NewReceipt(capture.ID, check.Window, status, version, text)
		if r.Planner.Observed(check, now, status, version, receipt.TextHash) != plan.Submit {
			return nil
		}
		block, err := r.Signer.Sign(receipt)
		if err != nil {
			r.Planner.Forget(check)
			return err
		}
		if status != plan.Available {
			text = ""
		}
		candidate = signed{receipt: receipt, text: text, block: block}
		if r.pending == nil {
			r.pending = make(map[uint64]signed)
		}
		r.pending[capture.ID] = candidate
	}
	bundle, err := r.bundle(ctx, candidate)
	if err != nil || len(bundle) == 0 {
		return err
	}
	if err := r.Submit(ctx, candidate.receipt, candidate.text, bundle); err != nil {
		return err
	}
	delete(r.pending, capture.ID)
	return nil
}

func (r *Runner) bundle(ctx context.Context, candidate signed) ([]byte, error) {
	receipt := candidate.receipt
	digest, err := attest.Digest(r.Signer.ChainID, r.Signer.RealmPath, receipt.CaptureID,
		receipt.WindowStart, receipt.Status, receipt.NormVersion, receipt.TextHash)
	if err != nil {
		return nil, err
	}
	blocks, err := r.Collect(ctx, receipt, candidate.block)
	if err != nil {
		return nil, err
	}
	seen := make(map[[32]byte]bool)
	var bundle []byte
	for _, block := range slices.Concat([][attest.AttestationSize]byte{candidate.block}, blocks) {
		key := [32]byte(block[:32])
		if seen[key] || !attest.Verify(key, digest, [64]byte(block[32:])) {
			continue
		}
		seen[key] = true
		active, err := r.Active(ctx, key)
		if err != nil {
			return nil, err
		}
		if !active {
			continue
		}
		bundle = append(bundle, block[:]...)
		if len(bundle)/attest.AttestationSize == r.Quorum {
			return bundle, nil
		}
	}
	return nil, nil
}
