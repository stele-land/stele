package stele

import (
	"crypto/sha256"
	"strings"
	"testing"
)

func TestRenderHomeWithoutCaptures(t *testing.T) {
	defer resetCaptures()()
	home := Render("")
	for _, want := range []string{"# Stele", "3 of 5", "run by the Stele team for this demo", "No capture yet."} {
		if !strings.Contains(home, want) {
			t.Fatalf("home page lacks %q:\n%s", want, home)
		}
	}
}

func TestRenderUnknownPages(t *testing.T) {
	defer resetCaptures()()
	for _, path := range []string{"nope", "receipt/", "receipt/x", "receipt/-1"} {
		if !strings.HasPrefix(Render(path), "# Not found") {
			t.Fatalf("%q: %s", path, Render(path))
		}
	}
	if got := Render("receipt/7"); !strings.Contains(got, "This capture does not exist.") {
		t.Fatalf("unknown capture: %s", got)
	}
}

func TestRenderCaptureHistory(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	waiting := Render("receipt/42")
	for _, want := range []string{"# Capture #42", "**Status:** Waiting for witnesses", "No certified receipt yet.", "No text certified yet."} {
		if !strings.Contains(waiting, want) {
			t.Fatalf("waiting capture lacks %q:\n%s", want, waiting)
		}
	}

	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), availableText, bundle(t, availableBlocks()[:3]))
	setCaptureTime(t, deletedWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 2, "1", [32]byte{}, "", bundle(t, deletedBlocks(t)[1:4]))
	getReceipt(receiptCaptureID, deletedWindow).Dissents = []Dissent{{Status: 1, NormVersion: "1", TextHash: availableHash(), Attestation: bundle(t, availableBlocks()[4:5])}}

	page := Render("receipt/42")
	for _, want := range []string{
		"**Status:** Deleted · 1 Dec 2026, 12:00 UTC",
		"**First window:** 30 Nov 2026, 12:00 UTC",
		"Last certified text, before it was deleted:",
		"> Nous ne relèverons pas la TVA en 2027\\.  \n",
		"### 30 Nov 2026, 12:00 UTC · Available",
		"- Signed by [witness](/r/stele/stele:witness/17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f8) `17aa9dd1`, [witness](/r/stele/stele:witness/c4b5c7985e192f04f709a0f47e1a8b5c65743da6f6ecaf6022c025fd3b911402) `c4b5c798`, [witness](/r/stele/stele:witness/cd46e09cae6cd6619038ac218da44048c560b1e37c58f6f353e72a0aec656d09) `cd46e09c`",
		"- Text hash `2ff512b6c32124c41dca75800df3b1b22ed9aef4f8253d87030ea32e545b7524`, text on chain",
		"### 1 Dec 2026, 12:00 UTC · Deleted",
		"- Dissent: [witness](/r/stele/stele:witness/c56449010e979eab303a7a8d57aba879834d593bb0b05d81d09b3cfd3d607830) `c5644901` saw a text with hash `2ff512b6c32124c4…`",
		"python3 docs/verify.py --realm gno.land/r/stele/stele --capture 42",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("receipt page lacks %q:\n%s", want, page)
		}
	}
	if strings.Index(page, "· Available") > strings.Index(page, "· Deleted\n") {
		t.Fatal("history is not in window order")
	}

	home := Render("")
	if !strings.Contains(home, "| [#42](/r/stele/stele:receipt/42) | Deleted · 1 Dec 2026, 12:00 UTC | https://example\\.com/tva |") {
		t.Fatalf("home page:\n%s", home)
	}
}

func TestRenderTextOnIPFS(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "once")()
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), "", bundle(t, availableBlocks()[:3]))
	page := Render("receipt/42")
	cid := "bafkreibp6ujlnqzbetcb3stvqag7hmnsf3m255hyeu6yoayoumxfiw3veq"
	if !strings.Contains(page, "## What it said\n\nThe text is on IPFS: `"+cid+"`") || !strings.Contains(page, "text on IPFS as `"+cid+"`") {
		t.Fatalf("IPFS text:\n%s", page)
	}
}

func TestRenderEscapesUserContent(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "once")()
	record := getCapture(receiptCaptureID)
	record.URL = "https://example.com/a](javascript:alert(1))<script>x</script>|"
	var key [32]byte
	copy(key[:], bundle(t, availableBlocks()[:1])[:32])
	w := witnesses[key]
	w.Operator = "**[pwn](https://evil.example)**"
	witnesses[key] = w
	setCaptureTime(t, availableWindow)
	text := "# Title\n<img src=x onerror=alert(1)>\n[click](javascript:alert(1))\nHeading?\n===\n| a | b |\n| --- | --- |"
	hash := sha256Sum(text)
	receipts.Set(captureKey(receiptCaptureID), nil)
	captureReceipts(receiptCaptureID, true).Set(windowKey(availableWindow), &Receipt{
		WindowStart: availableWindow, Status: 1, NormVersion: "1`**x**`", TextHash: hash, Text: text, TextOnChain: true,
		Attestations: bundle(t, availableBlocks()[:1]),
	})
	record.LastWindow, record.LastStatus, record.LastNormVersion, record.LastTextHash = availableWindow, 1, "1", hash
	record.LastTextWindow = availableWindow

	if page := Render("receipt/42"); !strings.Contains(page, "> \\# Title  \n> \\<img src=x onerror=alert\\(1\\)\\>  \n> \\[click\\]\\(javascript:alert\\(1\\)\\)  \n> Heading?  \n> \\===  \n> \\| a \\| b \\|  \n> \\| \\-\\-\\- \\| \\-\\-\\- \\|  \n") {
		t.Fatalf("captured text is not quoted literally:\n%s", page)
	}
	if page := Render("receipt/42"); !strings.Contains(page, "- Normalization version `` 1`**x**` ``\n") {
		t.Fatalf("normalization version escapes its code span:\n%s", page)
	}
	for _, page := range []string{Render("receipt/42"), Render("")} {
		for _, bad := range []string{"<script>", " <img", "> <img", "](javascript:", "[click]", "**[pwn]", "\n# Title", "> # Title", "> ===", "> | a", "`**x**`\n"} {
			if strings.Contains(page, bad) {
				t.Fatalf("unescaped %q in:\n%s", bad, page)
			}
		}
	}
}

func sha256Sum(text string) [32]byte {
	return sha256.Sum256([]byte(text))
}

func TestRenderTextAfterAccountLoss(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), availableText, bundle(t, availableBlocks()[:3]))
	appendUnavailable(2)
	page := Render("receipt/42")
	if !strings.Contains(page, "Last certified text, before the account became unavailable:\n\n> Nous ne relèverons pas la TVA en 2027\\.") {
		t.Fatalf("page:\n%s", page)
	}
}

func TestRenderTextOlderThanTheShownHistory(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), availableText, bundle(t, availableBlocks()[:3]))
	appendUnavailable(renderReceipts)
	page := Render("receipt/42")
	for _, want := range []string{
		"Only the latest 50 receipts are shown.",
		"Last certified text, before the account became unavailable:\n\n> Nous ne relèverons pas la TVA en 2027\\.",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("page lacks %q:\n%s", want, page)
		}
	}
	if strings.Contains(page, "· Available") || strings.Contains(page, "No text certified yet.") {
		t.Fatalf("the available receipt is not the 51st:\n%s", page)
	}
}
