package stele

import (
	"chain"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"gno.land/p/nt/avl/v0"
)

const (
	receiptCaptureID       = 42
	availableWindow  int64 = 1796040000
	deletedWindow    int64 = 1796126400
	availableText          = "Nous ne relèverons pas la TVA en 2027."
)

// availableBlocks are pubkey || signature of the five test witnesses for the
// available receipt of docs/CONTRACT.md (capture 42, window 1796040000,
// normVersion "1"), produced by witness/attest.Signer.
func availableBlocks() []string {
	return []string{
		"17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f84c944a64958405505fa560f78b03e755a728137e8f60d3820f3eb8960f1144d934ba4809691fde24dc9b0e670637aa0e022aeda15d60b7ba6ab6c0198cd68e0c",
		"c4b5c7985e192f04f709a0f47e1a8b5c65743da6f6ecaf6022c025fd3b9114023b34194eee2a27ff396e2d51e604f173fad9483813afe445e25288ae021d18a3670fa982fb4a9a94e12b651d0ebf2a4a5383b69a19915858a1c4fb434c4a520b",
		"cd46e09cae6cd6619038ac218da44048c560b1e37c58f6f353e72a0aec656d0963b39b7bf8296ee3ca0dae942fc6c591224817ad54df4a1bc7d81c5004dda5453afa276c1639507adb6e415a87552e9a28ab8a4f168858b76cb4ef6809c36c0a",
		"357724fcfc63b37be7fb4b5c627c85e8f4c5156e91f48e6224cb0ea0e27457cb11d95ca29f3ff144f020066a2396735e731e774331e4896d2d13d5d8a82e736a8b44167b3fafaf20279669e1629e7049ad8028e2edd0ab8e25bac5407bc16e06",
		"c56449010e979eab303a7a8d57aba879834d593bb0b05d81d09b3cfd3d60783098419db52d5eaca1189a54c703dd3796feb0993835e215a6547e0e447584826b1544d69d63964cf54c9a80ed0dd2c59ce7a81f1480c2684016e1c9958c421e04",
	}
}

// deletedBlocks returns pubkey || signature for the deleted receipt vector.
func deletedBlocks(t *testing.T) []string {
	var out []string
	for _, encoded := range witnessVectors() {
		out = append(out, encoded[:64]+encoded[192:])
	}
	return out
}

func bundle(t *testing.T, blocks []string) []byte {
	t.Helper()
	var out []byte
	for _, encoded := range blocks {
		raw, err := hex.DecodeString(encoded)
		if err != nil || len(raw) != 96 {
			t.Fatal("invalid attestation block")
		}
		out = append(out, raw...)
	}
	return out
}

// requirePanic runs a read-only function, which panics without crossing a realm.
func requirePanic(t *testing.T, f func(), want string) {
	t.Helper()
	defer func() {
		if got := recover(); got != want {
			t.Fatalf("panic: got %v, want %q", got, want)
		}
	}()
	f()
}

func availableHash() [32]byte {
	return sha256.Sum256([]byte(availableText))
}

// setupReceipts opens capture 42 and seats the five test witnesses. The
// returned function restores the previous realm state.
func setupReceipts(cur realm, t *testing.T, kind string) func() {
	t.Helper()
	if cur.PkgPath() != registrationRealm {
		t.Skip("receipt signatures are bound to " + registrationRealm)
	}
	oldCaptures, oldReceipts, oldChanges, oldRecords := captures, receipts, changes, witnessRecords
	captures, receipts, changes = avl.NewTree(), avl.NewTree(), avl.NewTree()
	witnessRecords = make(map[[32]byte]*WitnessRecord)
	captures.Set(captureKey(receiptCaptureID), &CaptureRecord{
		ID: receiptCaptureID, Kind: kind, URL: "https://example.com/tva", StartWindow: availableWindow,
	})
	var keys [][32]byte
	for _, encoded := range availableBlocks() {
		raw, _ := hex.DecodeString(encoded[:64])
		var key [32]byte
		copy(key[:], raw)
		witnesses[key] = Witness{Owner: witnessOwner, Bond: witnessBond}
		keys = append(keys, key)
	}
	activeWitnessCount = len(keys)
	ctx := testing.GetContext()
	ctx.ChainID = registrationChainID
	testing.SetContext(ctx)
	testing.SetOriginCaller(witnessOwner)
	testing.SetOriginSend(nil)
	return func() {
		captures, receipts, changes, witnessRecords = oldCaptures, oldReceipts, oldChanges, oldRecords
		for _, key := range keys {
			delete(witnesses, key)
		}
		activeWitnessCount = 0
	}
}

func TestSubmitAvailableReceiptWithText(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "once")()
	setCaptureTime(t, availableWindow+10)
	hash := availableHash()
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", hash, availableText, bundle(t, availableBlocks()[:3]))

	hashHex := hex.EncodeToString(hash[:])
	if got, want := Captures(0, 100), "42 once 0 1796040000 1796040000 1 1 "+hashHex+" https://example.com/tva\n"; got != want {
		t.Fatalf("Captures: %q, want %q", got, want)
	}
	attestations := strings.Join(availableBlocks()[:3], "")
	if got, want := Receipts(receiptCaptureID, 0, 100), "1796040000 1 1 "+hashHex+" 1 "+attestations+"\n"; got != want {
		t.Fatalf("Receipts: %q, want %q", got, want)
	}
	if got := ReceiptText(receiptCaptureID, availableWindow); got != availableText {
		t.Fatalf("ReceiptText: %q", got)
	}
	requireWitnessAbort(t, revive(func() {
		SubmitReceipt(cross(cur), receiptCaptureID, availableWindow+300, 2, "1", [32]byte{}, "", bundle(t, deletedBlocks(t)[:3]))
	}), "capture is already certified")
}

func TestSubmitReceiptsInWindowOrder(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	hash := availableHash()
	setCaptureTime(t, availableWindow+2*captureWindow-1)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", hash, "", bundle(t, availableBlocks()[2:]))
	requirePanic(t, func() { ReceiptText(receiptCaptureID, availableWindow) }, "receipt text is not stored on chain")

	setCaptureTime(t, deletedWindow)
	requireWitnessAbort(t, revive(func() {
		SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 1, "1", hash, "", bundle(t, availableBlocks()[:3]))
	}), "receipt does not change the capture state")
	SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 2, "1", [32]byte{}, "", bundle(t, deletedBlocks(t)))

	lines := strings.Split(strings.TrimSuffix(Receipts(receiptCaptureID, 0, 100), "\n"), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "1796040000 1 1 ") || !strings.HasPrefix(lines[1], "1796126400 2 1 "+strings.Repeat("00", 32)+" 0 ") {
		t.Fatalf("Receipts: %q", lines)
	}
	if got := Receipts(receiptCaptureID, availableWindow, 100); got != lines[1]+"\n" {
		t.Fatalf("Receipts after the first window: %q", got)
	}
	if got := Receipts(receiptCaptureID, 0, 1); got != lines[0]+"\n" {
		t.Fatalf("Receipts limit 1: %q", got)
	}
	for _, empty := range []string{Receipts(receiptCaptureID, deletedWindow, 100), Receipts(receiptCaptureID, 0, 0), Receipts(receiptCaptureID, 1<<62, 100), Receipts(receiptCaptureID, 9223372036854775807, 100)} {
		if empty != "" {
			t.Fatalf("expected no receipts, got %q", empty)
		}
	}
	if got := Receipts(receiptCaptureID, -5, 100); strings.Count(got, "\n") != 2 {
		t.Fatalf("Receipts after a negative window: %q", got)
	}
	setCaptureTime(t, deletedWindow+captureWindow)
	requireWitnessAbort(t, revive(func() {
		SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 1, "1", hash, "", bundle(t, availableBlocks()[:3]))
	}), "windowStart is before the capture or its last receipt")
}

func TestSubmitReceiptRejectsInvalidReceipts(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "once")()
	now := availableWindow + 10
	setCaptureTime(t, now)
	hash := availableHash()
	good := bundle(t, availableBlocks()[:3])
	long := strings.Repeat("a", maxOnChainText+1)
	longHash := sha256.Sum256([]byte(long))

	type call struct {
		id       uint64
		window   int64
		status   uint8
		version  string
		textHash [32]byte
		text     string
		att      []byte
		reason   string
	}
	corrupted := append([]byte(nil), good...)
	corrupted[len(corrupted)-1] ^= 1
	for _, c := range []call{
		{7, availableWindow, 1, "1", hash, "", good, "unknown capture"},
		{42, availableWindow, 0, "1", hash, "", good, "invalid receipt status"},
		{42, availableWindow, 4, "1", hash, "", good, "invalid receipt status"},
		{42, availableWindow, 1, "1", [32]byte{}, "", good, "text hash must be set only for an available text"},
		{42, availableWindow, 2, "1", hash, "", good, "text hash must be set only for an available text"},
		{42, availableWindow, 1, "", hash, "", good, "invalid normVersion"},
		{42, availableWindow, 1, "-", hash, "", good, "invalid normVersion"},
		{42, availableWindow, 1, "1 2", hash, "", good, "invalid normVersion"},
		{42, availableWindow, 1, "1 ", hash, "", good, "invalid normVersion"},
		{42, availableWindow, 1, "1\x00", hash, "", good, "invalid normVersion"},
		{42, availableWindow, 1, strings.Repeat("v", maxNormVersionLength+1), hash, "", good, "invalid normVersion"},
		{42, availableWindow, 1, "1", hash, availableText + ".", good, "text must be empty or the whole normalized text of at most 1024 bytes"},
		{42, availableWindow, 1, "1", longHash, long, good, "text must be empty or the whole normalized text of at most 1024 bytes"},
		{42, availableWindow + 1, 1, "1", hash, "", good, "windowStart must be a positive multiple of the capture window"},
		{42, 0, 1, "1", hash, "", good, "windowStart must be a positive multiple of the capture window"},
		{42, availableWindow + captureWindow, 1, "1", hash, "", good, "windowStart is not the current or previous window"},
		{42, availableWindow - captureWindow, 1, "1", hash, "", good, "windowStart is before the capture or its last receipt"},
		{42, availableWindow, 1, "1", hash, "", good[:2*96], "attestations do not reach the witness quorum"},
		{42, availableWindow, 1, "1", hash, "", corrupted, "attestations do not reach the witness quorum"},
		{42, availableWindow, 1, "2", hash, "", good, "attestations do not reach the witness quorum"},
		{42, availableWindow, 1, "1", hash, "", bundle(t, deletedBlocks(t)[:3]), "attestations do not reach the witness quorum"},
	} {
		requireWitnessAbort(t, revive(func() {
			SubmitReceipt(cross(cur), c.id, c.window, c.status, c.version, c.textHash, c.text, c.att)
		}), c.reason)
	}

	setCaptureTime(t, availableWindow+2*captureWindow)
	requireWitnessAbort(t, revive(func() {
		SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", hash, "", good)
	}), "windowStart is not the current or previous window")
	setCaptureTime(t, now)

	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 1)))
	requireWitnessAbort(t, revive(func() {
		SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", hash, "", good)
	}), "receipt submission does not accept a payment")
	testing.SetOriginSend(nil)

	testing.SetRealm(testing.NewCodeRealm("gno.land/r/test/another"))
	requireWitnessAbort(t, revive(func() {
		SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", hash, "", good)
	}), "receipt submission requires a direct wallet call")

	if Receipts(receiptCaptureID, 0, 100) != "" || getCapture(receiptCaptureID).LastWindow != 0 {
		t.Fatal("an invalid receipt was stored")
	}
}

func TestReceiptReadsRejectUnknownIDs(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "once")()
	requirePanic(t, func() { Receipts(7, 0, 100) }, "unknown capture")
	requirePanic(t, func() { ReceiptText(7, availableWindow) }, "unknown capture")
	requirePanic(t, func() { ReceiptText(receiptCaptureID, availableWindow) }, "unknown receipt")
	requirePanic(t, func() { ReceiptText(receiptCaptureID, -1) }, "unknown receipt")
	if got := Receipts(receiptCaptureID, 0, 100); got != "" {
		t.Fatalf("Receipts before any receipt: %q", got)
	}
}

func TestAddReceiptTextToCertifiedReceipt(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), "", bundle(t, availableBlocks()[:3]))
	before := Receipts(receiptCaptureID, 0, 100)

	add := func(windowStart int64, text string) func() {
		return func() { AddReceiptText(cross(cur), receiptCaptureID, windowStart, text) }
	}
	for _, tc := range []struct {
		window int64
		text   string
		want   string
	}{
		{availableWindow, "", "text must be the whole normalized text of at most 1024 bytes"},
		{availableWindow, availableText + " ", "text must be the whole normalized text of at most 1024 bytes"},
		{availableWindow, strings.Repeat("a", 1025), "text must be the whole normalized text of at most 1024 bytes"},
		{availableWindow + captureWindow, availableText, "unknown receipt"},
	} {
		requireWitnessAbort(t, revive(add(tc.window, tc.text)), tc.want)
	}
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 1)))
	requireWitnessAbort(t, revive(add(availableWindow, availableText)), "adding a receipt text does not accept a payment")
	testing.SetOriginSend(nil)
	if Receipts(receiptCaptureID, 0, 100) != before {
		t.Fatal("a rejected text changed the receipt")
	}

	add(availableWindow, availableText)()
	if got := ReceiptText(receiptCaptureID, availableWindow); got != availableText {
		t.Fatalf("ReceiptText: %q", got)
	}
	if got := Receipts(receiptCaptureID, 0, 100); got != strings.Replace(before, " 0 ", " 1 ", 1) {
		t.Fatalf("Receipts after adding the text: %q", got)
	}
	requireWitnessAbort(t, revive(add(availableWindow, availableText)), "receipt text is already stored on chain")

	setCaptureTime(t, deletedWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 2, "1", [32]byte{}, "", bundle(t, deletedBlocks(t)[:3]))
	requireWitnessAbort(t, revive(add(deletedWindow, availableText)), "text must be the whole normalized text of at most 1024 bytes")

	for _, text := range []string{"", strings.Repeat("a", maxOnChainText+1)} {
		window := deletedWindow + captureWindow
		captureReceipts(receiptCaptureID, false).Set(windowKey(window), &Receipt{WindowStart: window, Status: 1, NormVersion: "1", TextHash: sha256.Sum256([]byte(text))})
		requireWitnessAbort(t, revive(add(window, text)), "text must be the whole normalized text of at most 1024 bytes")
	}

	testing.SetRealm(testing.NewCodeRealm("gno.land/r/test/another"))
	requireWitnessAbort(t, revive(add(availableWindow, availableText)), "adding a receipt text requires a direct wallet call")
}
