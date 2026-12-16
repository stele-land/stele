package chain

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"

	"github.com/stele-land/stele/witness/attest"
)

// ReceiptCall contains the explicit Gno call arguments. The VM supplies the
// leading realm argument for a direct wallet call.
type ReceiptCall struct {
	PkgPath string   `json:"pkg_path"`
	Func    string   `json:"func"`
	Args    []string `json:"args"`
}

// PrepareReceiptCall builds a SubmitReceipt call without signing or
// broadcasting a transaction. bundle is the verified quorum from check.Runner.
func PrepareReceiptCall(pkgPath string, receipt attest.Receipt, text string, bundle []byte) (ReceiptCall, error) {
	if pkgPath == "" || receipt.CaptureID == 0 || receipt.WindowStart <= 0 ||
		receipt.Status < StatusAvailable || receipt.Status > StatusAccountUnavailable ||
		len(bundle) == 0 || len(bundle)%attest.AttestationSize != 0 {
		return ReceiptCall{}, fmt.Errorf("invalid receipt call arguments")
	}
	if receipt.Status != StatusAvailable {
		if text != "" || receipt.TextHash != ([32]byte{}) {
			return ReceiptCall{}, fmt.Errorf("unavailable receipt has text or a text hash")
		}
	} else if sha256.Sum256([]byte(text)) != receipt.TextHash {
		return ReceiptCall{}, fmt.Errorf("normalized text does not match the receipt hash")
	}
	// The receipt keeps the signed hash for texts too large to put on chain.
	if len(text) > 1024 {
		text = ""
	}
	return ReceiptCall{
		PkgPath: pkgPath,
		Func:    "SubmitReceipt",
		Args: []string{
			strconv.FormatUint(receipt.CaptureID, 10),
			strconv.FormatInt(receipt.WindowStart, 10),
			strconv.FormatUint(uint64(receipt.Status), 10),
			receipt.NormVersion,
			base64.StdEncoding.EncodeToString(receipt.TextHash[:]),
			text,
			base64.StdEncoding.EncodeToString(bundle),
		},
	}, nil
}

// PrepareAttestationCall builds a SubmitAttestation call for a dissent: the
// local block of a window whose certified receipt differs from it.
func PrepareAttestationCall(pkgPath string, receipt attest.Receipt, block [attest.AttestationSize]byte) (ReceiptCall, error) {
	if pkgPath == "" || receipt.CaptureID == 0 || receipt.WindowStart <= 0 ||
		receipt.Status < StatusAvailable || receipt.Status > StatusAccountUnavailable ||
		(receipt.Status == StatusAvailable) == (receipt.TextHash == [32]byte{}) {
		return ReceiptCall{}, fmt.Errorf("invalid attestation call arguments")
	}
	return ReceiptCall{
		PkgPath: pkgPath,
		Func:    "SubmitAttestation",
		Args: []string{
			strconv.FormatUint(receipt.CaptureID, 10),
			strconv.FormatInt(receipt.WindowStart, 10),
			strconv.FormatUint(uint64(receipt.Status), 10),
			receipt.NormVersion,
			base64.StdEncoding.EncodeToString(receipt.TextHash[:]),
			base64.StdEncoding.EncodeToString(block[:]),
		},
	}, nil
}
