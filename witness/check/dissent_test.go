package check

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stele-land/stele/witness/attest"
	"github.com/stele-land/stele/witness/chain"
	"github.com/stele-land/stele/witness/plan"
)

// certified returns capture as read after the quorum certified text for
// window.
func certified(capture chain.Capture, window int64, status uint8, text string) chain.Capture {
	receipt := attest.NewReceipt(capture.ID, window, status, "1", text)
	capture.LastWindow = window
	capture.LastStatus = status
	capture.LastNormVersion = "1"
	capture.LastTextHash = &receipt.TextHash
	return capture
}

type dissentCall struct {
	Receipt attest.Receipt
	Block   [attest.AttestationSize]byte
}

func dissentRunner(t *testing.T, seen string) (*Runner, *[]dissentCall, *int) {
	t.Helper()
	runner := batchRunner(t)
	runner.Quorum = 3
	observations := 0
	runner.Observe = func(context.Context, chain.Capture) (uint8, string, string, error) {
		observations++
		return plan.Available, "1", seen, nil
	}
	var calls []dissentCall
	runner.Dissent = func(_ context.Context, receipt attest.Receipt, block [attest.AttestationSize]byte) error {
		calls = append(calls, dissentCall{receipt, block})
		return nil
	}
	return runner, &calls, &observations
}

func TestRunDissentsWithTheSignedVersion(t *testing.T) {
	runner, calls, observations := dissentRunner(t, "what I saw")
	capture := chain.Capture{ID: 42, Kind: "once", StartWindow: 600}
	if err := runner.Run(t.Context(), capture, 600); err != nil {
		t.Fatal(err)
	}
	capture = certified(capture, 600, plan.Available, "what the others saw")
	for _, now := range []int64{601, 700, 899} {
		if err := runner.Run(t.Context(), capture, now); err != nil {
			t.Fatal(err)
		}
	}
	if len(*calls) != 1 || *observations != 1 {
		t.Fatalf("got %d dissents and %d observations, want 1 and 1", len(*calls), *observations)
	}
	want := attest.NewReceipt(42, 600, plan.Available, "1", "what I saw")
	block, err := runner.Signer.Sign(want)
	if err != nil {
		t.Fatal(err)
	}
	if got := (*calls)[0]; got.Receipt != want || got.Block != block {
		t.Fatalf("dissent %+v, want the block reserved for %+v", got.Receipt, want)
	}
}

func TestRunDoesNotDissentWhenItAgrees(t *testing.T) {
	runner, calls, _ := dissentRunner(t, "same text")
	capture := chain.Capture{ID: 42, Kind: "once", StartWindow: 600}
	if err := runner.Run(t.Context(), capture, 600); err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(t.Context(), certified(capture, 600, plan.Available, "same text"), 601); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 0 {
		t.Fatalf("dissented on a receipt it agrees with: %+v", *calls)
	}
}

func TestRunDissentsAgainstEachDifferentField(t *testing.T) {
	const accountUnavailable = 3
	for name, edit := range map[string]func(*chain.Capture){
		"status":      func(c *chain.Capture) { c.LastStatus = plan.Deleted },
		"normVersion": func(c *chain.Capture) { c.LastNormVersion = "2" },
	} {
		t.Run(name, func(t *testing.T) {
			runner, calls, _ := dissentRunner(t, "")
			runner.Observe = func(context.Context, chain.Capture) (uint8, string, string, error) {
				return accountUnavailable, "1", "", nil
			}
			capture := chain.Capture{ID: 42, Kind: "once", StartWindow: 600}
			if err := runner.Run(t.Context(), capture, 600); err != nil {
				t.Fatal(err)
			}
			capture = certified(capture, 600, accountUnavailable, "")
			edit(&capture)
			if err := runner.Run(t.Context(), capture, 601); err != nil {
				t.Fatal(err)
			}
			if len(*calls) != 1 {
				t.Fatalf("got %d dissents, want 1", len(*calls))
			}
		})
	}
}

func TestRunRetriesAFailedDissent(t *testing.T) {
	runner, calls, _ := dissentRunner(t, "what I saw")
	failure := errors.New("broadcast failed")
	attempts := 0
	record := runner.Dissent
	runner.Dissent = func(ctx context.Context, receipt attest.Receipt, block [attest.AttestationSize]byte) error {
		if attempts++; attempts == 1 {
			return failure
		}
		return record(ctx, receipt, block)
	}
	capture := chain.Capture{ID: 42, Kind: "once", StartWindow: 600}
	if err := runner.Run(t.Context(), capture, 600); err != nil {
		t.Fatal(err)
	}
	capture = certified(capture, 600, plan.Available, "what the others saw")
	if err := runner.Run(t.Context(), capture, 601); !errors.Is(err, failure) {
		t.Fatalf("error %v, want %v", err, failure)
	}
	if err := runner.Run(t.Context(), capture, 602); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 || len(*calls) != 1 {
		t.Fatalf("got %d attempts and %d dissents, want 2 and 1", attempts, len(*calls))
	}
}

func TestRunDissentsAfterSigningCloses(t *testing.T) {
	runner, calls, observations := dissentRunner(t, "what I saw")
	capture := chain.Capture{ID: 42, Kind: "once", StartWindow: 600}
	if err := runner.Run(t.Context(), capture, 600); err != nil {
		t.Fatal(err)
	}
	original, _, err := runner.Journal.load(42, 600)
	if err != nil {
		t.Fatal(err)
	}
	// Certified at windowStart + 599 and first seen at + 603.
	capture = certified(capture, 600, plan.Deleted, "")
	if err := runner.Run(t.Context(), capture, 1203); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0].Block != original.Block || (*calls)[0].Receipt != original.Receipt {
		t.Fatalf("got %d dissents, want 1 with the original block", len(*calls))
	}
	late := attest.NewReceipt(43, 600, plan.Available, "1", "signed late")
	if err := runner.Journal.reserve(runner.Signer, late, "signed late"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := runner.Journal.load(43, 600); err != nil || found {
		t.Fatalf("signed a closed window: found=%t, err=%v", found, err)
	}
	if *observations != 1 {
		t.Fatalf("observed %d times, want 1", *observations)
	}
}

func TestRunDissentsUntilTheDissentPeriodEnds(t *testing.T) {
	for _, tc := range []struct {
		now  int64
		want int
	}{{600 + dissentPeriod - 1, 1}, {600 + dissentPeriod, 0}} {
		runner, calls, _ := dissentRunner(t, "what I saw")
		capture := chain.Capture{ID: 42, Kind: "once", StartWindow: 600}
		if err := runner.Run(t.Context(), capture, 600); err != nil {
			t.Fatal(err)
		}
		capture = certified(capture, 600, plan.Available, "what the others saw")
		if err := runner.Run(t.Context(), capture, tc.now); err != nil {
			t.Fatal(err)
		}
		if len(*calls) != tc.want {
			t.Fatalf("at %d: got %d dissents, want %d", tc.now, len(*calls), tc.want)
		}
	}
}

func TestRunBatchDissentsAfterSigningCloses(t *testing.T) {
	runner, calls, _ := dissentRunner(t, "what I saw")
	window := time.Now().Unix()/300*300 - 600
	capture := chain.Capture{ID: 42, Kind: "once", StartWindow: window}
	if err := runner.Run(t.Context(), capture, window); err != nil {
		t.Fatal(err)
	}
	if err := runner.RunBatch(t.Context(), []chain.Capture{certified(capture, window, plan.Deleted, "")}, 1); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 {
		t.Fatalf("got %d dissents, want 1", len(*calls))
	}
}

func TestRunBatchSchedulesADissent(t *testing.T) {
	runner, calls, _ := dissentRunner(t, "what I saw")
	window := time.Now().Unix() / 300 * 300
	capture := chain.Capture{ID: 42, Kind: "once", StartWindow: window}
	if err := runner.Run(t.Context(), capture, window); err != nil {
		t.Fatal(err)
	}
	if err := runner.RunBatch(t.Context(), []chain.Capture{certified(capture, window, plan.Deleted, "")}, 1); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 {
		t.Fatalf("got %d dissents, want 1", len(*calls))
	}
}

func TestRunRequiresADissentCallback(t *testing.T) {
	runner, _, observations := dissentRunner(t, "text")
	runner.Dissent = nil
	if err := runner.Run(t.Context(), chain.Capture{ID: 42, Kind: "once", StartWindow: 600}, 600); err == nil || *observations != 0 {
		t.Fatalf("ran without a dissent callback: %v", err)
	}
}

func TestRunIgnoresACaptureWithoutTheCertifiedHash(t *testing.T) {
	runner, calls, _ := dissentRunner(t, "what I saw")
	capture := chain.Capture{ID: 42, Kind: "once", StartWindow: 600}
	if err := runner.Run(t.Context(), capture, 600); err != nil {
		t.Fatal(err)
	}
	capture.LastWindow, capture.LastStatus = 600, plan.Available
	if err := runner.Run(t.Context(), capture, 601); err != nil || len(*calls) != 0 {
		t.Fatalf("got %v and %d dissents without the certified hash", err, len(*calls))
	}
}

func TestRunDissentsOnceAcrossRestarts(t *testing.T) {
	runner, calls, _ := dissentRunner(t, "what I saw")
	capture := chain.Capture{ID: 42, Kind: "once", StartWindow: 600}
	if err := runner.Run(t.Context(), capture, 600); err != nil {
		t.Fatal(err)
	}
	capture = certified(capture, 600, plan.Available, "what the others saw")
	if err := runner.Run(t.Context(), capture, 601); err != nil {
		t.Fatal(err)
	}
	journal, err := OpenJournal(filepath.Dir(runner.Journal.dir), runner.Signer)
	if err != nil {
		t.Fatal(err)
	}
	restarted := Runner{
		Planner: &plan.Planner{Window: 300}, Signer: runner.Signer, Journal: journal, Quorum: 3,
		Observe: runner.Observe, Collect: runner.Collect, Active: runner.Active,
		Submit: runner.Submit, Dissent: runner.Dissent,
	}
	if err := restarted.Run(t.Context(), capture, 602); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 {
		t.Fatalf("got %d dissents across a restart, want 1", len(*calls))
	}
	if err := journal.Prune(600, 600); err != nil {
		t.Fatal(err)
	}
	if done, err := journal.dissented(42, 600); err != nil || done {
		t.Fatalf("prune kept the dissent mark: %t, %v", done, err)
	}
}

func TestRunDoesNotDissentWhenInactive(t *testing.T) {
	runner, calls, _ := dissentRunner(t, "what I saw")
	active := false
	runner.Active = func(context.Context, [32]byte) (bool, error) { return active, nil }
	capture := chain.Capture{ID: 42, Kind: "once", StartWindow: 600}
	if err := runner.Run(t.Context(), capture, 600); err != nil {
		t.Fatal(err)
	}
	capture = certified(capture, 600, plan.Available, "what the others saw")
	if err := runner.Run(t.Context(), capture, 601); err != nil || len(*calls) != 0 {
		t.Fatalf("an inactive witness dissented: %v, %d calls", err, len(*calls))
	}
	active = true
	if err := runner.Run(t.Context(), capture, 602); err != nil || len(*calls) != 1 {
		t.Fatalf("got %v and %d dissents once active, want 1", err, len(*calls))
	}
}
