package check

import (
	"context"
	"errors"
	"testing"

	"github.com/stele-land/stele/witness/attest"
	"github.com/stele-land/stele/witness/chain"
	"github.com/stele-land/stele/witness/plan"
)

func TestRunRetriesSameReceiptUntilQuorumAndSubmission(t *testing.T) {
	const window = 600
	signers := make([]*attest.Signer, 4)
	for i := range signers {
		seed := [32]byte{byte(i)}
		var err error
		signers[i], err = attest.NewSigner(seed[:], "dev", "gno.land/r/stele/stele")
		if err != nil {
			t.Fatal(err)
		}
	}
	capture := chain.Capture{ID: 42, StartWindow: window}
	want := attest.NewReceipt(capture.ID, window, plan.Available, "1", "text")
	var observations, collections, submissions int
	submissionErr := errors.New("submission failed")
	journal, err := OpenJournal(t.TempDir(), signers[0])
	if err != nil {
		t.Fatal(err)
	}
	r := Runner{
		Planner: &plan.Planner{Window: window},
		Signer:  signers[0],
		Journal: journal,
		Quorum:  3,
		Observe: func(context.Context, chain.Capture) (uint8, string, string, error) {
			observations++
			return plan.Available, "1", "text", nil
		},
		Active: func(_ context.Context, key [32]byte) (bool, error) {
			return key != signers[3].PublicKey(), nil
		},
		Collect: func(_ context.Context, receipt attest.Receipt, local [attest.AttestationSize]byte) ([][attest.AttestationSize]byte, error) {
			collections++
			if receipt != want {
				t.Fatalf("unexpected receipt: %+v", receipt)
			}
			blocks := [][attest.AttestationSize]byte{local}
			for _, i := range []int{1, 3, 2} {
				signedReceipt := receipt
				if collections == 1 && i == 2 {
					signedReceipt.WindowStart += window
				}
				block, err := signers[i].Sign(signedReceipt)
				if err != nil {
					t.Fatal(err)
				}
				blocks = append(blocks, block)
			}
			return blocks, nil
		},
		Submit: func(_ context.Context, receipt attest.Receipt, text string, bundle []byte) error {
			submissions++
			if receipt != want || text != "text" || len(bundle) != 3*attest.AttestationSize {
				t.Fatalf("unexpected submission: %+v, %q, %d bytes", receipt, text, len(bundle))
			}
			for i, signer := range signers[:3] {
				block, err := signer.Sign(want)
				if err != nil {
					t.Fatal(err)
				}
				if got := [attest.AttestationSize]byte(bundle[i*attest.AttestationSize:]); got != block {
					t.Fatalf("unexpected attestation at index %d", i)
				}
			}
			if submissions == 1 {
				return submissionErr
			}
			return nil
		},
		Dissent: func(context.Context, attest.Receipt, [attest.AttestationSize]byte) error {
			t.Fatal("dissented without a certified receipt")
			return nil
		},
	}
	for i, wantErr := range []error{nil, submissionErr, nil, nil} {
		if err := r.Run(t.Context(), capture, int64(window+i)); !errors.Is(err, wantErr) {
			t.Fatalf("poll %d: error %v, want %v", i, err, wantErr)
		}
	}
	if observations != 1 || collections != 3 || submissions != 2 {
		t.Fatalf("got %d observations, %d collections, %d submissions", observations, collections, submissions)
	}
}

func TestRunRestoresSignedWindowAndChecksNextWindow(t *testing.T) {
	seed := [32]byte{1}
	signer, err := attest.NewSigner(seed[:], "dev", "gno.land/r/stele/stele")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	capture := chain.Capture{ID: 42, Kind: "page", EveryMinutes: 5, StartWindow: 300, LastWindow: 300}
	text := "first observation"
	observations := 0
	var published []signed
	newRunner := func() Runner {
		t.Helper()
		journal, err := OpenJournal(dir, signer)
		if err != nil {
			t.Fatal(err)
		}
		return Runner{
			Planner: &plan.Planner{Window: 300},
			Signer:  signer,
			Journal: journal,
			Quorum:  3,
			Observe: func(context.Context, chain.Capture) (uint8, string, string, error) {
				observations++
				return plan.Available, "1", text, nil
			},
			Collect: func(_ context.Context, receipt attest.Receipt, block [attest.AttestationSize]byte) ([][attest.AttestationSize]byte, error) {
				published = append(published, signed{Receipt: receipt, Block: block})
				return nil, nil
			},
			Active: func(context.Context, [32]byte) (bool, error) { return true, nil },
			Submit: func(context.Context, attest.Receipt, string, []byte) error {
				t.Fatal("submitted without quorum")
				return nil
			},
			Dissent: func(context.Context, attest.Receipt, [attest.AttestationSize]byte) error {
				t.Fatal("dissented without a certified receipt")
				return nil
			},
		}
	}

	first := newRunner()
	if err := first.Run(t.Context(), capture, 600); err != nil {
		t.Fatal(err)
	}
	text = "changed after restart"
	restarted := newRunner()
	if err := restarted.Run(t.Context(), capture, 601); err != nil {
		t.Fatal(err)
	}
	if len(published) != 2 || published[0] != published[1] || observations != 1 {
		t.Fatalf("restart must publish the original block without observing again: %+v", published)
	}

	if err := restarted.Run(t.Context(), capture, 900); err != nil {
		t.Fatal(err)
	}
	if len(published) != 4 || published[2] != published[0] || observations != 2 {
		t.Fatalf("next window must check again and still collect the old receipt: %+v", published)
	}
	if want := attest.NewReceipt(capture.ID, 900, plan.Available, "1", text); published[3].Receipt != want {
		t.Fatalf("got %+v, want %+v", published[3].Receipt, want)
	}
}
