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
	r := Runner{
		Planner: &plan.Planner{Window: window},
		Signer:  signers[0],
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
