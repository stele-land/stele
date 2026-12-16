package chain

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"github.com/stele-land/stele/witness/attest"
)

func TestPrepareReceiptCall(t *testing.T) {
	const pkg = "gno.land/r/stele/stele"
	for _, text := range []string{"é", strings.Repeat("é", 513)} {
		receipt := attest.NewReceipt(42, 600, StatusAvailable, "1", text)
		bundle := make([]byte, 3*attest.AttestationSize)
		bundle[0] = 1
		call, err := PrepareReceiptCall(pkg, receipt, text, bundle)
		if err != nil {
			t.Fatal(err)
		}
		inline := text
		if len(text) > 1024 {
			inline = ""
		}
		want := []string{"42", "600", "1", "1",
			base64.StdEncoding.EncodeToString(receipt.TextHash[:]), inline,
			base64.StdEncoding.EncodeToString(bundle)}
		if call.PkgPath != pkg || call.Func != "SubmitReceipt" || !slices.Equal(call.Args, want) {
			t.Fatalf("unexpected call: %+v", call)
		}
		if _, err := PrepareReceiptCall(pkg, receipt, text+"!", bundle); err == nil {
			t.Fatal("accepted text with a different hash")
		}
	}
}

func TestPrepareAttestationCall(t *testing.T) {
	const pkg = "gno.land/r/stele/stele"
	receipt := attest.NewReceipt(42, 600, StatusAvailable, "1", "seen")
	var block [attest.AttestationSize]byte
	block[0], block[95] = 1, 2
	call, err := PrepareAttestationCall(pkg, receipt, block)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"42", "600", "1", "1",
		base64.StdEncoding.EncodeToString(receipt.TextHash[:]),
		base64.StdEncoding.EncodeToString(block[:])}
	if call.PkgPath != pkg || call.Func != "SubmitAttestation" || !slices.Equal(call.Args, want) {
		t.Fatalf("unexpected call: %+v", call)
	}
	deleted := attest.NewReceipt(42, 600, StatusDeleted, "1", "")
	if _, err := PrepareAttestationCall(pkg, deleted, block); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []attest.Receipt{
		{CaptureID: 42, WindowStart: 600, Status: StatusAvailable, NormVersion: "1"},
		{CaptureID: 42, WindowStart: 600, Status: StatusDeleted, NormVersion: "1", TextHash: receipt.TextHash},
		{CaptureID: 0, WindowStart: 600, Status: StatusDeleted, NormVersion: "1"},
		{CaptureID: 42, WindowStart: 0, Status: StatusDeleted, NormVersion: "1"},
		{CaptureID: 42, WindowStart: 600, Status: 4, NormVersion: "1"},
	} {
		if _, err := PrepareAttestationCall(pkg, bad, block); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	if _, err := PrepareAttestationCall("", receipt, block); err == nil {
		t.Fatal("accepted an empty realm path")
	}
}
