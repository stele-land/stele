package stele

import (
	"chain"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

// signedVersion encodes a ReportEquivocation version from a test block
// (pubkey || signature hex).
func signedVersion(t *testing.T, status uint8, normVersion string, textHash [32]byte, block string) []byte {
	t.Helper()
	raw, err := hex.DecodeString(block)
	if err != nil || len(raw) != 96 {
		t.Fatal("invalid test block")
	}
	out := []byte{status}
	out = binary.BigEndian.AppendUint16(out, uint16(len(normVersion)))
	out = append(out, normVersion...)
	out = append(out, textHash[:]...)
	return append(out, raw[32:]...)
}

func blockKey(block string) [32]byte {
	raw, _ := hex.DecodeString(block[:64])
	var key [32]byte
	copy(key[:], raw)
	return key
}

func resetSlashes() func() {
	old, oldBonds := slashedWitnesses, slashedBonds
	slashedWitnesses, slashedBonds = make(map[[32]byte]Slash), 0
	return func() { slashedWitnesses, slashedBonds = old, oldBonds }
}

func TestReportEquivocationSlashesWitness(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	defer resetSlashes()()
	setCaptureTime(t, availableWindow+7*86400)
	key := blockKey(availableBlocks()[0])
	available := signedVersion(t, 1, "1", availableHash(), availableBlocks()[0])
	deleted := signedVersion(t, 2, "1", [32]byte{}, deletedAtAvailableBlocks()[0])

	ReportEquivocation(cross(cur), receiptCaptureID, availableWindow, key, available, deleted)

	if _, ok := GetWitness(key); ok || activeWitnessCount != 4 || isActiveWitness(key) {
		t.Fatal("the witness is still registered")
	}
	slash, ok := GetSlashedWitness(key)
	if !ok || slash.Witness.Owner != witnessOwner || slash.Witness.Bond != witnessBond || slash.CaptureID != receiptCaptureID ||
		slash.WindowStart != availableWindow || slash.Reporter != witnessOwner || slash.At != availableWindow+7*86400 {
		t.Fatalf("slash: %+v", slash)
	}
	if slashedBonds != witnessBond {
		t.Fatalf("slashed bonds: %d", slashedBonds)
	}
	requireWitnessAbort(t, revive(func() {
		ReportEquivocation(cross(cur), receiptCaptureID, availableWindow, key, available, deleted)
	}), "witness is not registered")

	// Two available versions with different texts also conflict, and an
	// exiting witness keeps its bond at stake.
	other := blockKey(availableBlocks()[1])
	exiting := witnesses[other]
	exiting.WithdrawAfter = availableWindow + 8*86400
	witnesses[other] = exiting
	activeWitnessCount--
	ReportEquivocation(cross(cur), receiptCaptureID, availableWindow, other,
		signedVersion(t, 1, "1", sha256.Sum256([]byte(otherText)), otherTextBlocks()[1]),
		signedVersion(t, 1, "1", availableHash(), availableBlocks()[1]))
	if _, ok := GetSlashedWitness(other); !ok || activeWitnessCount != 3 || slashedBonds != 2*witnessBond {
		t.Fatal("the exiting witness was not slashed")
	}
}

func TestSlashedKeyCannotRegisterAgain(cur realm, t *testing.T) {
	defer resetSlashes()()
	key, proof := registrationProofFixture(t)
	slashedWitnesses[key] = Slash{}
	admissions[key] = true
	defer delete(admissions, key)
	testing.SetOriginCaller(witnessOwner)
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", witnessBond)))
	defer testing.SetOriginSend(nil)
	requireWitnessAbort(t, revive(func() {
		RegisterWitness(cross(cur), key, registrationOperator, proof)
	}), "witness key was slashed")
	testing.SetOriginSend(nil)
	oldAdmin := committeeAdmin
	defer func() { committeeAdmin = oldAdmin }()
	committeeAdmin = witnessOwner
	requireWitnessAbort(t, revive(func() {
		AdmitWitness(cross(cur), key)
	}), "witness key was slashed")
}

func TestReportEquivocationRejectsInvalidReports(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	defer resetSlashes()()
	setCaptureTime(t, availableWindow)
	key := blockKey(availableBlocks()[0])
	available := signedVersion(t, 1, "1", availableHash(), availableBlocks()[0])
	deleted := signedVersion(t, 2, "1", [32]byte{}, deletedAtAvailableBlocks()[0])
	otherKeyDeleted := signedVersion(t, 2, "1", [32]byte{}, deletedAtAvailableBlocks()[1])
	resigned := append([]byte(nil), available...)
	resigned[len(resigned)-1] ^= 1

	for _, tc := range []struct {
		id     uint64
		window int64
		key    [32]byte
		a, b   []byte
		want   string
	}{
		{receiptCaptureID, availableWindow, key, available, available, "versions do not conflict"},
		{receiptCaptureID, availableWindow, key, available, otherKeyDeleted, "version B: invalid signature"},
		{receiptCaptureID, availableWindow, key, resigned, deleted, "version A: invalid signature"},
		{receiptCaptureID, availableWindow + captureWindow, key, available, deleted, "version A: invalid signature"},
		{receiptCaptureID + 1, availableWindow, key, available, deleted, "version A: invalid signature"},
		{receiptCaptureID, availableWindow, key, available[:len(available)-1], deleted, "version A: signed version has the wrong length"},
		{receiptCaptureID, availableWindow, key, available, deleted[:2], "version B: signed version is too short"},
		{receiptCaptureID, availableWindow, key, signedVersion(t, 4, "1", [32]byte{}, deletedAtAvailableBlocks()[0]), deleted, "invalid receipt status"},
		{receiptCaptureID, availableWindow, key, signedVersion(t, 2, "1", availableHash(), deletedAtAvailableBlocks()[0]), available, "text hash must be set only for an available text"},
		{receiptCaptureID, availableWindow, key, signedVersion(t, 2, "", [32]byte{}, deletedAtAvailableBlocks()[0]), available, "invalid normVersion"},
		{receiptCaptureID, availableWindow, [32]byte{1}, available, deleted, "witness is not registered"},
	} {
		requireWitnessAbort(t, revive(func() {
			ReportEquivocation(cross(cur), tc.id, tc.window, tc.key, tc.a, tc.b)
		}), tc.want)
	}

	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 1)))
	requireWitnessAbort(t, revive(func() {
		ReportEquivocation(cross(cur), receiptCaptureID, availableWindow, key, available, deleted)
	}), "equivocation report does not accept a payment")
	testing.SetOriginSend(nil)

	testing.SetRealm(testing.NewCodeRealm("gno.land/r/test/another"))
	requireWitnessAbort(t, revive(func() {
		ReportEquivocation(cross(cur), receiptCaptureID, availableWindow, key, available, deleted)
	}), "equivocation report requires a direct wallet call")

	if !isActiveWitness(key) || activeWitnessCount != 5 || len(slashedWitnesses) != 0 || slashedBonds != 0 {
		t.Fatal("an invalid report slashed a witness")
	}
}

func TestDisagreementIsNotEquivocation(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	defer resetSlashes()()
	setCaptureTime(t, availableWindow)
	// Two witnesses that saw different things signed one version each: no
	// single key signed both, so nothing can be reported.
	requireWitnessAbort(t, revive(func() {
		ReportEquivocation(cross(cur), receiptCaptureID, availableWindow, blockKey(availableBlocks()[0]),
			signedVersion(t, 1, "1", availableHash(), availableBlocks()[0]),
			signedVersion(t, 2, "1", [32]byte{}, deletedAtAvailableBlocks()[1]))
	}), "version B: invalid signature")
}
