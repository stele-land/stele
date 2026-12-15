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
