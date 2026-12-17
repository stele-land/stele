package stele

import (
	"strings"
	"testing"

	"gno.land/p/nt/avl/v0"
)

func resetChanges() func() {
	old := changes
	changes = avl.NewTree()
	return func() { changes = old }
}

func TestRecordChange(t *testing.T) {
	defer resetCaptures()()
	defer resetChanges()()
	page := &CaptureRecord{ID: 9, Kind: "page", URL: "https://example.com/terms", ListID: 3}
	captures.Set(captureKey(9), page)
	text := func(b byte) [32]byte { return [32]byte{b} }
	state := func(window int64, status uint8, norm string, hash [32]byte) *CaptureRecord {
		c := *page
		c.LastWindow, c.LastStatus, c.LastNormVersion, c.LastTextHash = window, status, norm, hash
		return &c
	}

	for _, tc := range []struct {
		name          string
		before, after *CaptureRecord
		want          string
	}{
		{"first receipt", state(0, 0, "", [32]byte{}), state(600, 1, "1", text(1)), ""},
		{"modified", state(600, 1, "1", text(1)), state(900, 1, "1", text(2)), "modified"},
		{"deleted", state(600, 1, "1", text(1)), state(900, 2, "1", [32]byte{}), "deleted"},
		{"account unavailable", state(600, 1, "1", text(1)), state(900, 3, "1", [32]byte{}), ""},
		{"new normVersion", state(600, 1, "1", text(1)), state(900, 1, "2", text(2)), ""},
		{"deleted with new normVersion", state(600, 1, "1", text(1)), state(900, 2, "2", [32]byte{}), ""},
		{"back after deletion", state(600, 2, "1", [32]byte{}), state(900, 1, "1", text(1)), ""},
		{"deleted after unavailable", state(600, 3, "1", [32]byte{}), state(900, 2, "1", [32]byte{}), ""},
	} {
		size := changes.Size()
		recordChange(tc.before, tc.after)
		if tc.want == "" {
			if changes.Size() != size {
				t.Fatalf("%s: recorded a change", tc.name)
			}
			continue
		}
		if changes.Size() != size+1 {
			t.Fatalf("%s: no change recorded", tc.name)
		}
		c := changes.Get(captureKey(uint64(size + 1))).(*Change)
		if c.ID != uint64(size+1) || c.Kind != tc.want || c.CaptureID != 9 || c.WindowStart != 900 || c.PreviousWindow != 600 {
			t.Fatalf("%s: %+v", tc.name, c)
		}
	}

	want := "1 modified 9 900 600 3 https://example.com/terms\n" +
		"2 deleted 9 900 600 3 https://example.com/terms\n"
	if got := Changes(0, 100); got != want {
		t.Fatalf("Changes:\n%s\nwant:\n%s", got, want)
	}
	if got := Changes(1, 100); got != want[strings.Index(want, "\n")+1:] {
		t.Fatalf("Changes after 1: %q", got)
	}
	if got := Changes(0, 1); got != want[:strings.Index(want, "\n")+1] {
		t.Fatalf("Changes limit 1: %q", got)
	}
	for _, empty := range []string{Changes(2, 100), Changes(0, 0), Changes(0, -1), Changes(1<<63, 100)} {
		if empty != "" {
			t.Fatalf("expected no changes, got %q", empty)
		}
	}
}

func TestChangesCapsThePage(t *testing.T) {
	defer resetCaptures()()
	defer resetChanges()()
	captures.Set(captureKey(1), &CaptureRecord{ID: 1, Kind: "page", URL: "https://example.com/"})
	for id := uint64(1); id <= maxChangesPage+5; id++ {
		changes.Set(captureKey(id), &Change{ID: id, Kind: "modified", CaptureID: 1})
	}
	if lines := strings.Count(Changes(0, 1000), "\n"); lines != maxChangesPage {
		t.Fatalf("%d lines, want %d", lines, maxChangesPage)
	}
}

func TestDeletionReceiptRecordsAChange(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	defer resetChanges()()
	oldLists := watchlists
	defer func() { watchlists = oldLists }()
	watchlists = avl.NewTree()
	watchlists.Set(captureKey(4), &Watchlist{ID: 4})
	getCapture(receiptCaptureID).ListID = 4
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), "", bundle(t, availableBlocks()[:3]))
	if changes.Size() != 0 {
		t.Fatal("the first receipt recorded a change")
	}
	setCaptureTime(t, deletedWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 2, "1", [32]byte{}, "", bundle(t, deletedBlocks(t)))
	want := "1 deleted 42 1796126400 1796040000 4 https://example.com/tva\n"
	if got := Changes(0, 10); got != want {
		t.Fatalf("Changes: %q, want %q", got, want)
	}
}
