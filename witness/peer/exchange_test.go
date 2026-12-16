package peer_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stele-land/stele/witness/attest"
	"github.com/stele-land/stele/witness/chain"
	"github.com/stele-land/stele/witness/check"
	"github.com/stele-land/stele/witness/peer"
	"github.com/stele-land/stele/witness/plan"
)

func TestRunnerCollectsQuorumOverHTTP(t *testing.T) {
	const domain = "gno.land/r/stele/stele"
	receipt := attest.NewReceipt(42, 600, plan.Available, "1", "text")
	var endpoints []string
	var local *attest.Signer
	for i := range 3 {
		seed := [32]byte{byte(i)}
		signer, err := attest.NewSigner(seed[:], "dev", domain)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			local = signer
			continue
		}
		exchange := peer.New("dev", domain, nil, time.Minute)
		block, err := signer.Sign(receipt)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := exchange.Collect(t.Context(), receipt, block); err != nil {
			t.Fatal(err)
		}
		server := httptest.NewServer(exchange.Handler())
		t.Cleanup(server.Close)
		endpoints = append(endpoints, server.URL)
	}
	missing := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(missing.Close)
	exchange := peer.New("dev", domain, append(endpoints, missing.URL), time.Minute)

	called := false
	journal, err := check.OpenJournal(t.TempDir(), local)
	if err != nil {
		t.Fatal(err)
	}
	runner := check.Runner{
		Planner: &plan.Planner{Window: 300},
		Signer:  local,
		Journal: journal,
		Quorum:  3,
		Observe: func(context.Context, chain.Capture) (uint8, string, string, error) {
			return plan.Available, "1", "text", nil
		},
		Collect: exchange.Collect,
		Active:  func(context.Context, [32]byte) (bool, error) { return true, nil },
		Submit: func(_ context.Context, got attest.Receipt, text string, bundle []byte) error {
			if got != receipt || len(bundle) != 3*attest.AttestationSize {
				t.Fatalf("unexpected receipt or quorum: %+v, %d bytes", got, len(bundle))
			}
			call, err := chain.PrepareReceiptCall(domain, got, text, bundle)
			called = call.Func == "SubmitReceipt"
			return err
		},
		Dissent: func(context.Context, attest.Receipt, [attest.AttestationSize]byte) error {
			t.Fatal("dissented without a certified receipt")
			return nil
		},
	}
	if err := runner.Run(t.Context(), chain.Capture{ID: 42, StartWindow: 600}, 600); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("quorum did not produce a SubmitReceipt call")
	}
}
