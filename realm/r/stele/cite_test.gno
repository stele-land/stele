package stele

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"gno.land/p/stele/receipt"
)

func TestCiteCertifiedReceipts(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	if IsCertified(receiptCaptureID) {
		t.Fatal("a capture without receipt is certified")
	}
	if _, ok := Content(receiptCaptureID); ok {
		t.Fatal("a capture without receipt has content")
	}
	if _, ok := LastText(receiptCaptureID); ok {
		t.Fatal("a capture without receipt has a text")
	}

	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), availableText, bundle(t, availableBlocks()[:3]))
	setCaptureTime(t, deletedWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 2, "1", [32]byte{}, "", bundle(t, deletedBlocks(t)[1:4]))

	if !IsCertified(receiptCaptureID) {
		t.Fatal("a certified capture is not certified")
	}
	latest, ok := Content(receiptCaptureID)
	if !ok || latest.CaptureID != receiptCaptureID || latest.URL != "https://example.com/tva" || latest.WindowStart != deletedWindow ||
		latest.Status != receipt.Deleted || latest.Text != "" || latest.TextOnChain || latest.TextHash != ([32]byte{}) || latest.NormVersion != "1" {
		t.Fatalf("Content: %+v, %v", latest, ok)
	}
	if len(latest.Witnesses) != 3 || latest.Witnesses[0] != blockKeyHex(deletedBlocks(t)[1]) || latest.Witnesses[2] != blockKeyHex(deletedBlocks(t)[3]) {
		t.Fatalf("witnesses: %x", latest.Witnesses)
	}

	said, ok := LastText(receiptCaptureID)
	if !ok || said.WindowStart != availableWindow || said.Status != receipt.Available || said.Text != availableText {
		t.Fatalf("LastText after the deletion: %+v, %v", said, ok)
	}

	first, ok := ReceiptAt(receiptCaptureID, availableWindow)
	if !ok || first.Status != receipt.Available || first.Text != availableText || !first.TextOnChain || first.TextHash != availableHash() ||
		first.TextCID() != "bafkreibp6ujlnqzbetcb3stvqag7hmnsf3m255hyeu6yoayoumxfiw3veq" || len(first.Witnesses) != 3 {
		t.Fatalf("ReceiptAt: %+v, %v", first, ok)
	}

	// The returned value is a copy: changing it does not change the realm.
	first.Witnesses[0] = [32]byte{}
	first.Text = "changed"
	if again, _ := ReceiptAt(receiptCaptureID, availableWindow); again.Witnesses[0] != blockKeyHex(availableBlocks()[0]) || again.Text != availableText {
		t.Fatal("the receipt was changed through its copy")
	}
}

func TestCiteUnknownReceipts(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	if IsCertified(7) {
		t.Fatal("an unknown capture is certified")
	}
	for _, tc := range []struct {
		id     uint64
		window int64
	}{{7, availableWindow}, {receiptCaptureID, availableWindow}, {receiptCaptureID, availableWindow + captureWindow}} {
		if _, ok := ReceiptAt(tc.id, tc.window); ok {
			t.Fatalf("ReceiptAt(%d, %d) found a receipt", tc.id, tc.window)
		}
	}
	if _, ok := Content(7); ok {
		t.Fatal("an unknown capture has content")
	}
	if _, ok := LastText(7); ok {
		t.Fatal("an unknown capture has a text")
	}
	if receipts.Size() != 0 {
		t.Fatal("a read created receipt state")
	}
	setCaptureTime(t, deletedWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 2, "1", [32]byte{}, "", bundle(t, deletedBlocks(t)[1:4]))
	if _, ok := LastText(receiptCaptureID); ok {
		t.Fatal("a capture that was only seen deleted has a text")
	}
}

func blockKeyHex(block string) [32]byte {
	raw, _ := hex.DecodeString(block[:64])
	var key [32]byte
	copy(key[:], raw)
	return key
}

// laterTextBlocks are three witnesses signing otherText as available for
// capture 42 in the window after availableWindow.
func laterTextBlocks() []string {
	return []string{
		"17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f8eefb4e432c519dc74cdfb91fef0e7fdbc713a592e34628aa0f54b9b51581638ad0e2ad81ba8a69439274cc6045ecd7348840553d297c85f106f00b7a40ce2604",
		"c4b5c7985e192f04f709a0f47e1a8b5c65743da6f6ecaf6022c025fd3b911402f0f46c4b1c109178f1c9d924c14c737767d0af8b4c218f0d8c553d7a4bd44e910781dbfd623ef3d2c140b986bbf907127ef15dce6239678f14d09e32fc0bbe0c",
		"cd46e09cae6cd6619038ac218da44048c560b1e37c58f6f353e72a0aec656d09a3804292920235636db2d0599962c1cc1ad97b1818c0510b9546c637fd37ddc2c06ef1b043d01996ae61f4a16799ca1b57be76800f93ae0a136c59b4506e5b00",
	}
}

func TestLastTextIsTheLatestAvailableText(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), availableText, bundle(t, availableBlocks()[:3]))
	later := availableWindow + captureWindow
	setCaptureTime(t, later)
	SubmitReceipt(cross(cur), receiptCaptureID, later, 1, "1", sha256.Sum256([]byte(otherText)), otherText, bundle(t, laterTextBlocks()))
	setCaptureTime(t, deletedWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 2, "1", [32]byte{}, "", bundle(t, deletedBlocks(t)[1:4]))

	said, ok := LastText(receiptCaptureID)
	if !ok || said.WindowStart != later || said.Text != otherText {
		t.Fatalf("LastText: %+v, %v", said, ok)
	}
}

// appendUnavailable writes count alternating deleted and unavailable receipts
// after the last one. Certifying that many windows would need signatures for
// each, so the history is written directly.
func appendUnavailable(count int) {
	record := getCapture(receiptCaptureID)
	tree := captureReceipts(receiptCaptureID, true)
	window := record.LastWindow
	if window == 0 {
		window = availableWindow
	}
	for i := 0; i < count; i++ {
		window += captureWindow
		status := uint8(2 + i%2)
		tree.Set(windowKey(window), &Receipt{WindowStart: window, Status: status, NormVersion: "1"})
		record.LastWindow, record.LastStatus, record.LastNormVersion, record.LastTextHash = window, status, "1", [32]byte{}
	}
}

func TestLastTextAfterALongUnavailableHistory(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	appendUnavailable(300)
	if _, ok := LastText(receiptCaptureID); ok {
		t.Fatal("a capture that never had text has a text")
	}

	defer setupReceipts(cur, t, "page")()
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), availableText, bundle(t, availableBlocks()[:3]))
	appendUnavailable(300)
	said, ok := LastText(receiptCaptureID)
	if !ok || said.WindowStart != availableWindow || said.Text != availableText {
		t.Fatalf("LastText: %+v, %v", said, ok)
	}
	if latest, _ := Content(receiptCaptureID); latest.Status != receipt.AccountUnavailable {
		t.Fatalf("latest status %d, want account unavailable", latest.Status)
	}
}
