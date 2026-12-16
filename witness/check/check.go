// Package check runs scheduled witness observations and submits matching receipts.
package check

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/stele-land/stele/witness/attest"
	"github.com/stele-land/stele/witness/chain"
	"github.com/stele-land/stele/witness/plan"
)

// Runner processes scheduled captures for one signing key. Call RunBatch on
// each poll, including while receipts are waiting for peers.
type Runner struct {
	Planner *plan.Planner
	Signer  *attest.Signer
	Journal *Journal
	Quorum  int
	Observe func(context.Context, chain.Capture) (status uint8, normVersion, text string, err error)
	// Collect publishes the local block and returns candidate blocks for the receipt.
	Collect func(context.Context, attest.Receipt, [attest.AttestationSize]byte) ([][attest.AttestationSize]byte, error)
	// Active supplies the current committee membership for a candidate key.
	Active func(context.Context, [32]byte) (bool, error)
	// Submit returns nil after the receipt is certified.
	Submit func(context.Context, attest.Receipt, string, []byte) error
	// Dissent publishes the local block of a window whose certified receipt
	// differs from it (SubmitAttestation).
	Dissent func(context.Context, attest.Receipt, [attest.AttestationSize]byte) error

	mu sync.Mutex // protects Planner and completed

	// completed tracks the last successfully delivered window in this process.
	completed map[uint64]int64
}

type signed struct {
	Receipt attest.Receipt
	Text    string
	Block   [attest.AttestationSize]byte
}

// Run schedules a new check independently of collection for older open windows.
func (r *Runner) Run(ctx context.Context, capture chain.Capture, now int64) error {
	if r.Planner == nil || r.Planner.Window <= 0 || r.Signer == nil || r.Journal == nil ||
		r.Quorum <= 0 || r.Observe == nil || r.Collect == nil || r.Active == nil || r.Submit == nil || r.Dissent == nil {
		return fmt.Errorf("incomplete witness check configuration")
	}
	current := now / r.Planner.Window * r.Planner.Window
	if err := r.prune(current); err != nil {
		return err
	}
	r.mu.Lock()
	check, due, checkErr := r.Planner.Due(capture, now)
	r.mu.Unlock()
	if checkErr == nil && due {
		checkErr = r.observe(ctx, check, now)
	}
	if err := r.dissent(ctx, capture); err != nil {
		checkErr = errors.Join(checkErr, err)
	}
	for _, window := range []int64{current - r.Planner.Window, current} {
		r.mu.Lock()
		completed := r.completed[capture.ID]
		r.mu.Unlock()
		if window <= max(capture.LastWindow, completed) {
			continue
		}
		if err := r.deliver(ctx, capture.ID, window); err != nil {
			checkErr = errors.Join(checkErr, err)
		}
	}
	return checkErr
}

// dissentPeriod matches the realm: a dissent is accepted until this many
// seconds after the window starts.
const dissentPeriod = 3600

// prune stops signing two windows back, when the realm stops certifying, but
// keeps the signed blocks until the dissent period of their window is over.
func (r *Runner) prune(current int64) error {
	if err := r.Journal.Prune(current-2*r.Planner.Window, current-dissentPeriod); err != nil {
		return fmt.Errorf("prune receipt journal: %w", err)
	}
	return nil
}

func (r *Runner) observe(ctx context.Context, check plan.Check, now int64) error {
	_, found, err := r.Journal.load(check.Capture.ID, check.Window)
	if err != nil || found {
		return err
	}
	status, version, text, err := r.Observe(ctx, check.Capture)
	if err != nil {
		return err
	}
	receipt := attest.NewReceipt(check.Capture.ID, check.Window, status, version, text)
	r.mu.Lock()
	decision := r.Planner.Observed(check, now, status, version, receipt.TextHash)
	r.mu.Unlock()
	if decision != plan.Submit {
		return nil
	}
	if status != plan.Available {
		text = ""
	}
	err = r.Journal.reserve(r.Signer, receipt, text)
	if err != nil {
		r.mu.Lock()
		r.Planner.Forget(check)
		r.mu.Unlock()
	}
	return err
}

// dissentDue returns the journal entry of the latest certified window when the
// quorum certified something else. The journal holds at most one signature per
// window, so a dissent never signs a second version of the same window.
func (r *Runner) dissentDue(capture chain.Capture) (signed, bool, error) {
	window := capture.LastWindow
	if capture.LastTextHash == nil {
		return signed{}, false, nil
	}
	if done, err := r.Journal.dissented(capture.ID, window); err != nil || done {
		return signed{}, false, err
	}
	candidate, found, err := r.Journal.load(capture.ID, window)
	if err != nil || !found {
		return signed{}, false, err
	}
	receipt := candidate.Receipt
	if receipt.Status == capture.LastStatus && receipt.NormVersion == capture.LastNormVersion &&
		receipt.TextHash == *capture.LastTextHash {
		return signed{}, false, nil
	}
	return candidate, true, nil
}

func (r *Runner) dissent(ctx context.Context, capture chain.Capture) error {
	candidate, due, err := r.dissentDue(capture)
	if err != nil || !due {
		return err
	}
	// The realm only takes dissents from active witnesses.
	active, err := r.Active(ctx, r.Signer.PublicKey())
	if err != nil || !active {
		return err
	}
	if err := r.Dissent(ctx, candidate.Receipt, candidate.Block); err != nil {
		return err
	}
	return r.Journal.markDissented(capture.ID, capture.LastWindow)
}

func (r *Runner) deliver(ctx context.Context, captureID uint64, window int64) error {
	candidate, found, err := r.Journal.load(captureID, window)
	if err != nil || !found {
		return err
	}
	if err := syncDirectory(r.Journal.dir); err != nil {
		return err
	}
	bundle, err := r.bundle(ctx, candidate)
	if err != nil || len(bundle) == 0 {
		return err
	}
	if err := r.Submit(ctx, candidate.Receipt, candidate.Text, bundle); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.completed == nil {
		r.completed = make(map[uint64]int64)
	}
	r.completed[captureID] = window
	return nil
}

func (r *Runner) bundle(ctx context.Context, candidate signed) ([]byte, error) {
	receipt := candidate.Receipt
	digest, err := attest.Digest(r.Signer.ChainID, r.Signer.RealmPath, receipt.CaptureID,
		receipt.WindowStart, receipt.Status, receipt.NormVersion, receipt.TextHash)
	if err != nil {
		return nil, err
	}
	if [32]byte(candidate.Block[:32]) != r.Signer.PublicKey() ||
		!attest.Verify(r.Signer.PublicKey(), digest, [64]byte(candidate.Block[32:])) {
		return nil, fmt.Errorf("invalid local signature for capture %d window %d", receipt.CaptureID, receipt.WindowStart)
	}
	blocks, err := r.Collect(ctx, receipt, candidate.Block)
	if err != nil {
		return nil, err
	}
	seen := make(map[[32]byte]bool)
	var bundle []byte
	for _, block := range slices.Concat([][attest.AttestationSize]byte{candidate.Block}, blocks) {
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
