// PKGPATH: gno.land/r/test/news

// A news realm that publishes a correction only when Stele certified the
// original statement. It reads receipts through the Stele realm and the shared
// receipt type.
package news

import (
	"gno.land/p/stele/receipt"
	"gno.land/r/stele/stele"
)

// Correction quotes what a source said, with its Stele proof.
func Correction(captureID uint64) string {
	r, ok := stele.Content(captureID)
	if !ok {
		return "no certified statement for this capture"
	}
	if r.Status != receipt.Available {
		said, ok := stele.LastText(captureID)
		if !ok {
			return r.URL + " is " + r.StatusName() + ", no text was certified"
		}
		return r.URL + " said: " + said.Text + " (proof " + said.TextCID() + "), then it was " + r.StatusName()
	}
	return r.URL + " said: " + r.Text + " (proof " + r.TextCID() + ")"
}

func main() {
	println(stele.IsCertified(1))
	println(Correction(1))
	_, ok := stele.ReceiptAt(1, 1234568100)
	println(ok)
	_, ok = stele.LastText(1)
	println(ok)
}

// Output:
// false
// no certified statement for this capture
// false
// false
