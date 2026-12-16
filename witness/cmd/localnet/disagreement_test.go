package main

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stele-land/stele/witness/attest"
	"github.com/stele-land/stele/witness/chain"
)

func TestDisagreementCall(t *testing.T) {
	certified := attest.NewReceipt(42, 300, 1, "v1", "original")
	local := attest.NewReceipt(42, 300, 1, "v2", "conflicting")
	var bundle string
	for _, name := range []string{"w1", "w2", "w5"} {
		b, err := signer(name).Sign(certified)
		if err != nil {
			t.Fatal(err)
		}
		bundle += fmt.Sprintf("%x", b)
	}
	for _, tc := range []struct {
		name, member, method string
		window               int64
	}{
		{"minority", "w4", "SubmitAttestation", 300},
		{"same key", "w5", "ReportEquivocation", 300},
		{"wrong window", "w5", "", 600},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := fmt.Sprintf("%d 1 v1 %x 1 %s\n", tc.window, certified.TextHash, bundle)
			data := base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("(%q string)", line)))
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"result":{"response":{"ResponseBase":{"Data":%q}}}}`, data)
			}))
			defer srv.Close()
			s := signer(tc.member)
			block, err := s.Sign(local)
			if err != nil {
				t.Fatal(err)
			}
			call, err := disagreementCall(t.Context(), chain.NewClient(srv.URL), local, block)
			if tc.method == "" {
				if err == nil {
					t.Fatal("accepted a different window")
				}
				return
			}
			if err != nil || call.Func != tc.method {
				t.Fatalf("got %s, %v", call.Func, err)
			}
			if call.Func == "SubmitAttestation" {
				if call.Args[5] != base64.StdEncoding.EncodeToString(block[:]) {
					t.Fatal("changed dissent block")
				}
				return
			}
			if len(call.Args) != 5 || call.Args[0] != "42" || call.Args[1] != "300" || call.Args[2] != base64.StdEncoding.EncodeToString(block[:32]) {
				t.Fatal("wrong proof identity")
			}
			for i, r := range []attest.Receipt{certified, local} {
				signed, err := s.Sign(r)
				if err != nil {
					t.Fatal(err)
				}
				want := fmt.Sprintf("%c%c%c%s%s%s", r.Status, 0, 2, r.NormVersion, r.TextHash[:], signed[32:])
				raw, err := base64.StdEncoding.DecodeString(call.Args[3+i])
				if err != nil || string(raw) != want {
					t.Fatalf("invalid signed version %d", i)
				}
			}
		})
	}
}
