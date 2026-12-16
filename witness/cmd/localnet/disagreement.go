package main

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"strconv"

	"github.com/stele-land/stele/witness/attest"
	"github.com/stele-land/stele/witness/chain"
)

// Read just the certified window, even if a newer receipt arrived since polling.
func disagreementCall(ctx context.Context, client *chain.Client, local attest.Receipt, block [attest.AttestationSize]byte) (chain.ReceiptCall, error) {
	expr := fmt.Sprintf("Receipts(%d, %d, 1)", local.CaptureID, local.WindowStart-1)
	raw, err := client.QEvalString(ctx, realm, expr)
	if err != nil {
		return chain.ReceiptCall{}, err
	}
	rows, err := chain.ParseReceipts(raw)
	if err != nil {
		return chain.ReceiptCall{}, err
	}
	if len(rows) != 1 || rows[0].WindowStart != local.WindowStart {
		return chain.ReceiptCall{}, fmt.Errorf("missing certified receipt for capture %d window %d", local.CaptureID, local.WindowStart)
	}
	certified := rows[0]
	if certified.Status == local.Status && certified.NormVersion == local.NormVersion && certified.TextHash == local.TextHash {
		return chain.ReceiptCall{}, fmt.Errorf("local observation agrees with certified receipt")
	}
	key := [32]byte(block[:32])
	for _, a := range certified.Attestations {
		if a.PubKey != key {
			continue
		}
		// The realm rejects a dissent from a signer of the certified receipt.
		return chain.ReceiptCall{PkgPath: realm, Func: "ReportEquivocation", Args: []string{
			strconv.FormatUint(local.CaptureID, 10),
			strconv.FormatInt(local.WindowStart, 10),
			base64.StdEncoding.EncodeToString(key[:]),
			signedVersion(certified.Status, certified.NormVersion, certified.TextHash, a.Signature),
			signedVersion(local.Status, local.NormVersion, local.TextHash, [64]byte(block[32:])),
		}}, nil
	}
	return chain.PrepareAttestationCall(realm, local, block)
}

// Match attest.ParseSignedVersion in the realm.
func signedVersion(status uint8, norm string, hash [32]byte, signature [64]byte) string {
	raw := binary.BigEndian.AppendUint16([]byte{status}, uint16(len(norm)))
	raw = append(raw, norm...)
	raw = append(raw, hash[:]...)
	raw = append(raw, signature[:]...)
	return base64.StdEncoding.EncodeToString(raw)
}
