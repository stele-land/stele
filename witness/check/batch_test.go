package check

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stele-land/stele/witness/attest"
	"github.com/stele-land/stele/witness/chain"
	"github.com/stele-land/stele/witness/plan"
)

func TestRunBatchPrioritizesExpiringWindows(t *testing.T) {
	runner := batchRunner(t)
	window := time.Now().Unix() / 300 * 300
	var observed []uint64
	runner.Observe = func(_ context.Context, capture chain.Capture) (uint8, string, string, error) {
		observed = append(observed, capture.ID)
		return plan.Available, "1", "text", nil
	}
	captures := []chain.Capture{{ID: 1, StartWindow: window}, {ID: 2, StartWindow: window - 300}}
	if err := runner.RunBatch(t.Context(), captures, 1); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(observed, []uint64{2, 1}) {
		t.Fatalf("observed captures in order %v, want [2 1]", observed)
	}
}

func TestRunBatchSubmitsWhileAnotherCaptureIsSlow(t *testing.T) {
	runner := batchRunner(t)
	window := time.Now().Unix() / 300 * 300
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	submitted := make(chan uint64, 2)
	runner.Observe = func(ctx context.Context, capture chain.Capture) (uint8, string, string, error) {
		if capture.ID == 1 {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return 0, "", "", ctx.Err()
			}
		} else {
			select {
			case <-started:
			case <-ctx.Done():
				return 0, "", "", ctx.Err()
			}
		}
		return plan.Available, "1", "text", nil
	}
	runner.Submit = func(_ context.Context, receipt attest.Receipt, _ string, _ []byte) error {
		submitted <- receipt.CaptureID
		return nil
	}
	done := make(chan error, 1)
	go func() {
		done <- runner.RunBatch(ctx, []chain.Capture{{ID: 1, StartWindow: window}, {ID: 2, StartWindow: window}}, 2)
	}()
	select {
	case id := <-submitted:
		if id != 2 {
			t.Errorf("first submission was capture %d, want 2", id)
		}
	case <-ctx.Done():
		t.Error("fast capture did not submit while the first capture was blocked")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func batchRunner(t *testing.T) *Runner {
	t.Helper()
	signer, err := attest.NewSigner(make([]byte, 32), "dev", "gno.land/r/stele/stele")
	if err != nil {
		t.Fatal(err)
	}
	journal, err := OpenJournal(t.TempDir(), signer)
	if err != nil {
		t.Fatal(err)
	}
	return &Runner{
		Planner: &plan.Planner{Window: 300},
		Signer:  signer,
		Journal: journal,
		Quorum:  1,
		Collect: func(context.Context, attest.Receipt, [attest.AttestationSize]byte) ([][attest.AttestationSize]byte, error) {
			return nil, nil
		},
		Active: func(context.Context, [32]byte) (bool, error) { return true, nil },
		Submit: func(context.Context, attest.Receipt, string, []byte) error { return nil },
		Dissent: func(context.Context, attest.Receipt, [attest.AttestationSize]byte) error {
			t.Error("dissented without a certified receipt")
			return nil
		},
	}
}
