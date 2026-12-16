package stele

import (
	"chain"
	"chain/banker"
	"strconv"
	"testing"
)

// payOwners gives the first n test witnesses distinct owners and funds the
// realm with the escrow of capture 42.
func payOwners(t *testing.T, n int, escrow int64) []address {
	t.Helper()
	var owners []address
	for i, encoded := range availableBlocks()[:n] {
		key := bundle(t, []string{encoded})
		var pubkey [32]byte
		copy(pubkey[:], key[:32])
		owner := chain.PackageAddress("gno.land/r/test/owner" + strconv.Itoa(i))
		witnesses[pubkey] = Witness{Owner: owner, Bond: witnessBond}
		owners = append(owners, owner)
	}
	getCapture(receiptCaptureID).Escrow = escrow
	getCapture(receiptCaptureID).Requester = otherWallet
	testing.IssueCoins(chain.PackageAddress(registrationRealm), chain.NewCoins(chain.NewCoin("ugnot", escrow)))
	return owners
}

func balances(owners []address) []int64 {
	bank := banker.NewReadonlyBanker()
	var out []int64
	for _, owner := range owners {
		out = append(out, bank.GetCoin(owner, "ugnot"))
	}
	return out
}

func TestReceiptPaysItsSigners(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "once")()
	owners := payOwners(t, 5, 250_001)
	before := balances(owners)
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), "", bundle(t, availableBlocks()[1:4]))

	after := balances(owners)
	want := []int64{0, 83_335, 83_333, 83_333, 0}
	for i := range owners {
		if after[i]-before[i] != want[i] {
			t.Fatalf("owner %d got %d, want %d", i, after[i]-before[i], want[i])
		}
	}
	if getCapture(receiptCaptureID).Escrow != 0 {
		t.Fatal("escrow was not settled")
	}
	requireWitnessAbort(t, revive(func() { RefundCapture(cross(cur), receiptCaptureID) }), "capture is certified")
}

func TestOnlyTheFirstReceiptIsPaid(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	owners := payOwners(t, 5, 250_000)
	before := balances(owners)
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), "", bundle(t, availableBlocks()[:4]))
	setCaptureTime(t, deletedWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 2, "1", [32]byte{}, "", bundle(t, deletedBlocks(t)))

	after := balances(owners)
	want := []int64{62_500, 62_500, 62_500, 62_500, 0}
	for i := range owners {
		if after[i]-before[i] != want[i] {
			t.Fatalf("owner %d got %d, want %d", i, after[i]-before[i], want[i])
		}
	}
}

func TestReceiptAfterTheCaptureDeadline(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "once")()
	record := getCapture(receiptCaptureID)
	setCaptureTime(t, availableWindow)
	record.StartWindow = availableWindow - captureDeadline
	requireWitnessAbort(t, revive(func() {
		SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), "", bundle(t, availableBlocks()[:3]))
	}), "capture expired without a certified receipt")
	record.StartWindow = availableWindow - captureDeadline + captureWindow
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), "", bundle(t, availableBlocks()[:3]))
}

func TestWatchlistCaptureHasNoDeadline(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	setCaptureTime(t, availableWindow)
	getCapture(receiptCaptureID).StartWindow = availableWindow - 2*captureDeadline
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), "", bundle(t, availableBlocks()[:3]))
}

func TestRefundCaptureWithoutReceipt(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "once")()
	payOwners(t, 0, 300_000)
	requester := []address{otherWallet}
	before := balances(requester)
	refundAt := availableWindow + captureDeadline + 2*captureWindow
	refund := func() { RefundCapture(cross(cur), receiptCaptureID) }

	setCaptureTime(t, refundAt-1)
	requireWitnessAbort(t, revive(refund), "capture can still be certified")
	setCaptureTime(t, refundAt)
	requireWitnessAbort(t, revive(func() { RefundCapture(cross(cur), 7) }), "unknown capture")
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 1)))
	requireWitnessAbort(t, revive(refund), "refund does not accept a payment")
	testing.SetOriginSend(nil)

	refund()
	if got := balances(requester)[0] - before[0]; got != 300_000 || getCapture(receiptCaptureID).Escrow != 0 {
		t.Fatalf("refund sent %d", got)
	}
	requireWitnessAbort(t, revive(refund), "capture escrow is already settled")

	testing.SetRealm(testing.NewCodeRealm("gno.land/r/test/another"))
	requireWitnessAbort(t, revive(refund), "refund requires a direct wallet call")
}
