package stele

import (
	"chain"
	"strings"
	"testing"
	"time"

	"gno.land/p/nt/avl/v0"
)

// resetCaptures empties the capture tree and returns a function that restores it.
// resetCaptures empties the captures and the changes between their receipts.
func resetCaptures() func() {
	oldCaptures, oldChanges := captures, changes
	captures, changes = avl.NewTree(), avl.NewTree()
	return func() { captures, changes = oldCaptures, oldChanges }
}

func setCaptureTime(t *testing.T, unix int64) {
	t.Helper()
	ctx := testing.GetContext()
	ctx.Time = time.Unix(unix, 0)
	testing.SetContext(ctx)
}

func TestCaptureHoldsEscrowAndListsCapture(cur realm, t *testing.T) {
	defer resetCaptures()()
	testing.SetOriginCaller(witnessOwner)
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 300_000)))

	setCaptureTime(t, 1796040000)
	if id := Capture(cross(cur), "https://example.com/a"); id != 1 {
		t.Fatalf("first capture id %d, want 1", id)
	}
	setCaptureTime(t, 1796040001)
	if id := Capture(cross(cur), "http://example.com/b?x=1"); id != 2 {
		t.Fatalf("second capture id %d, want 2", id)
	}

	record := captures.Get(captureKey(1)).(*CaptureRecord)
	if record.Requester != witnessOwner || record.Escrow != 300_000 || record.Kind != "once" {
		t.Fatal("capture did not record the requester and escrow")
	}
	want := "1 once 0 1796040000 0 0 - - https://example.com/a\n" +
		"2 once 0 1796040300 0 0 - - http://example.com/b?x=1\n"
	if got := Captures(0, 100); got != want {
		t.Fatalf("Captures:\n%s\nwant:\n%s", got, want)
	}
	if got := Captures(1, 100); got != want[strings.Index(want, "\n")+1:] {
		t.Fatalf("Captures after 1: %q", got)
	}
	if got := Captures(0, 1); got != want[:strings.Index(want, "\n")+1] {
		t.Fatalf("Captures limit 1: %q", got)
	}
	for _, empty := range []string{Captures(2, 100), Captures(0, 0), Captures(0, -1), Captures(1<<63, 100)} {
		if empty != "" {
			t.Fatalf("expected no captures, got %q", empty)
		}
	}
}

func TestCapturesLineAfterReceipt(t *testing.T) {
	defer resetCaptures()()
	hash := [32]byte{0xab}
	captures.Set(captureKey(1), &CaptureRecord{
		ID: 1, Kind: "once", URL: "https://example.com/a", StartWindow: 1796040000,
		LastWindow: 1796040000, LastStatus: 1, LastNormVersion: "1", LastTextHash: hash,
	})
	want := "1 once 0 1796040000 1796040000 1 1 ab" + strings.Repeat("00", 31) + " https://example.com/a\n"
	if got := Captures(0, 100); got != want {
		t.Fatalf("Captures: %q, want %q", got, want)
	}
}

func TestCapturesCapsThePage(t *testing.T) {
	defer resetCaptures()()
	for id := uint64(1); id <= maxCapturesPage+5; id++ {
		captures.Set(captureKey(id), &CaptureRecord{ID: id, Kind: "once", URL: "https://example.com/"})
	}
	if lines := strings.Count(Captures(0, 1000), "\n"); lines != maxCapturesPage {
		t.Fatalf("page has %d lines, want %d", lines, maxCapturesPage)
	}
	if lines := strings.Count(Captures(maxCapturesPage, 1000), "\n"); lines != 5 {
		t.Fatalf("second page has %d lines, want 5", lines)
	}
}

func TestCaptureRejectsInvalidCalls(cur realm, t *testing.T) {
	defer resetCaptures()()
	testing.SetOriginCaller(witnessOwner)
	for _, payment := range []chain.Coins{
		nil,
		chain.NewCoins(chain.NewCoin("ugnot", minCapturePrice-1)),
		chain.NewCoins(chain.NewCoin("uatom", minCapturePrice)),
		chain.NewCoins(chain.NewCoin("ugnot", minCapturePrice), chain.NewCoin("uatom", 1)),
	} {
		testing.SetOriginSend(payment)
		requireWitnessAbort(t, revive(func() {
			Capture(cross(cur), "https://example.com/a")
		}), "send at least the minimum capture price in ugnot")
	}

	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", minCapturePrice)))
	for raw, reason := range map[string]string{
		"": "url must be valid UTF-8 and at most 2048 bytes",
		"https://example.com/" + strings.Repeat("a", maxCaptureURLLength): "url must be valid UTF-8 and at most 2048 bytes",
		"https://example.com/\xff":                                        "url must be valid UTF-8 and at most 2048 bytes",
		"https://example.com/a b":                                         "url must not contain whitespace or control characters",
		"https://example.com/a\nb":                                        "url must not contain whitespace or control characters",
		"https://example.com/a\u00a0":                                     "url must not contain whitespace or control characters",
		"https://example.com/a\x00":                                       "url must not contain whitespace or control characters",
		"ftp://example.com/a":                                             "url must be an absolute http or https URL",
		"example.com/a":                                                   "url must be an absolute http or https URL",
		"https:///a":                                                      "url must be an absolute http or https URL",
		"https://:443/a":                                                  "url must be an absolute http or https URL",
		"https://[]/a":                                                    "url must be an absolute http or https URL",
	} {
		requireWitnessAbort(t, revive(func() { Capture(cross(cur), raw) }), reason)
	}

	testing.SetRealm(testing.NewCodeRealm("gno.land/r/test/another"))
	requireWitnessAbort(t, revive(func() {
		Capture(cross(cur), "https://example.com/a")
	}), "capture requires a direct wallet call")
	if captures.Size() != 0 {
		t.Fatal("an invalid call opened a capture")
	}
}

func TestNextWindowStart(t *testing.T) {
	for in, want := range map[int64]int64{1796040000: 1796040000, 1796040001: 1796040300, 1796040299: 1796040300} {
		if got := nextWindowStart(in); got != want {
			t.Fatalf("nextWindowStart(%d) = %d, want %d", in, got, want)
		}
	}
}
