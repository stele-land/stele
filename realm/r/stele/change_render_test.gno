package stele

import (
	"strconv"
	"strings"
	"testing"

	"gno.land/p/nt/avl/v0"
)

func TestRenderChangesWithoutChanges(t *testing.T) {
	defer resetCaptures()()
	for _, page := range []string{Render("changes"), Render("")} {
		if !strings.Contains(page, "No deletion or modification certified yet.") {
			t.Fatalf("page:\n%s", page)
		}
	}
	for _, path := range []string{"changes/0", "changes/x", "changes/-1", "changes/1/2"} {
		if !strings.HasPrefix(Render(path), "# Not found") {
			t.Fatalf("%q: %s", path, Render(path))
		}
	}
}

func TestRenderDeletedPage(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	oldLists := watchlists
	defer func() { watchlists = oldLists }()
	watchlists = avl.NewTree()
	watchlists.Set(captureKey(4), &Watchlist{ID: 4, Name: "Taxes [x](javascript:1)"})
	getCapture(receiptCaptureID).ListID = 4
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), availableText, bundle(t, availableBlocks()[:3]))
	setCaptureTime(t, deletedWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 2, "1", [32]byte{}, "", bundle(t, deletedBlocks(t)))

	feed := Render("changes")
	want := "## Deleted · 1 Dec 2026, 12:00 UTC\n\n" +
		"**Source:** https://example\\.com/tva  \n" +
		"**Receipts:** [capture #42](/r/stele/stele:receipt/42) · watchlist Taxes \\[x\\]\\(javascript:1\\)\n\n" +
		"Before, certified 30 Nov 2026, 12:00 UTC:\n\n" +
		"> Nous ne relèverons pas la TVA en 2027\\.  \n\n"
	if !strings.Contains(feed, want) || strings.Contains(feed, "After,") || strings.Contains(feed, "Older changes") {
		t.Fatalf("feed:\n%s\nwant:\n%s", feed, want)
	}
	home := Render("")
	for _, want := range []string{
		"## Deleted and modified\n\n| When | Change | Source |\n| --- | --- | --- |\n" +
			"| 1 Dec 2026, 12:00 UTC | [Deleted](/r/stele/stele:receipt/42) | https://example\\.com/tva |\n",
		"[All changes](/r/stele/stele:changes)",
	} {
		if !strings.Contains(home, want) {
			t.Fatalf("home lacks %q:\n%s", want, home)
		}
	}
}

// addChange stores two certified receipts of a page capture and the change
// between them, as SubmitReceipt does.
func addChange(id uint64, before, after *Receipt) {
	captures.Set(captureKey(id), &CaptureRecord{ID: id, Kind: "page", URL: "https://example.com/" + strconv.FormatUint(id, 10)})
	tree := captureReceipts(id, true)
	tree.Set(windowKey(before.WindowStart), before)
	tree.Set(windowKey(after.WindowStart), after)
	record := getCapture(id)
	record.LastWindow, record.LastStatus, record.LastNormVersion = before.WindowStart, before.Status, before.NormVersion
	previous := *record
	record.LastWindow, record.LastStatus, record.LastTextHash = after.WindowStart, after.Status, after.TextHash
	recordChange(&previous, record)
}

func TestRenderModifiedPage(t *testing.T) {
	defer resetCaptures()()
	oldReceipts := receipts
	defer func() { receipts = oldReceipts }()
	receipts = avl.NewTree()
	long := "<b>Prices</b> " + strings.Repeat("é", 300)
	addChange(7,
		&Receipt{WindowStart: 600, Status: 1, NormVersion: "1", TextHash: sha256Sum(long), Text: long, TextOnChain: true},
		&Receipt{WindowStart: 900, Status: 1, NormVersion: "1", TextHash: sha256Sum("new")})

	feed := Render("changes")
	before := "> \\<b\\>Prices\\</b\\> " + strings.Repeat("é", excerptRune-len([]rune("<b>Prices</b> "))) + "…  \n\n"
	for _, want := range []string{
		"## Modified · 1 Jan 1970, 00:15 UTC\n\n",
		"Before, certified 1 Jan 1970, 00:10 UTC:\n\n" + before,
		"After, certified 1 Jan 1970, 00:15 UTC:\n\nThe text is on IPFS: `" + textCID(sha256Sum("new")) + "`\n\n",
	} {
		if !strings.Contains(feed, want) {
			t.Fatalf("feed lacks %q:\n%s", want, feed)
		}
	}
	if strings.Contains(feed, "<b>") || strings.Contains(feed, "watchlist") {
		t.Fatalf("feed:\n%s", feed)
	}
}

func TestRenderChangesPages(t *testing.T) {
	defer resetCaptures()()
	oldReceipts := receipts
	defer func() { receipts = oldReceipts }()
	receipts = avl.NewTree()
	for id := uint64(1); id <= 45; id++ {
		addChange(id,
			&Receipt{WindowStart: 600, Status: 1, NormVersion: "1", TextHash: sha256Sum("a"), Text: "a", TextOnChain: true},
			&Receipt{WindowStart: 900, Status: 2, NormVersion: "1"})
	}
	sources := func(page string) []string {
		var ids []string
		for _, line := range strings.Split(page, "\n") {
			if rest, ok := strings.CutPrefix(line, "**Source:** https://example\\.com/"); ok {
				ids = append(ids, strings.TrimSuffix(rest, "  "))
			}
		}
		return ids
	}
	for _, tc := range []struct {
		path        string
		first, last string
		count       int
		older       string
	}{
		{"changes", "45", "26", 20, "changes/26"},
		{"changes/26", "25", "6", 20, "changes/6"},
		{"changes/6", "5", "1", 5, ""},
		{"changes/1000", "45", "26", 20, "changes/26"},
	} {
		page := Render(tc.path)
		got := sources(page)
		if len(got) != tc.count || got[0] != tc.first || got[len(got)-1] != tc.last {
			t.Fatalf("%s: %v", tc.path, got)
		}
		link := "[Older changes](/r/stele/stele:" + tc.older + ")"
		if (tc.older != "") != strings.Contains(page, link) || (tc.older == "" && strings.Contains(page, "Older changes")) {
			t.Fatalf("%s: older link %q:\n%s", tc.path, tc.older, page)
		}
	}
	if page := Render("changes/1"); len(sources(page)) != 0 || !strings.Contains(page, "No older change.") {
		t.Fatalf("changes/1:\n%s", page)
	}
	home := Render("")
	if strings.Count(home, "| [Deleted](") != homeChanges ||
		!strings.Contains(home, "[Deleted](/r/stele/stele:receipt/45) | https://example\\.com/45 |\n| ") ||
		!strings.Contains(home, "https://example\\.com/41 |\n\n[All changes]") {
		t.Fatalf("home does not list changes 45 to 41:\n%s", home)
	}
}
