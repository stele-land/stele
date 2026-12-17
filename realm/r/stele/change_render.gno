package stele

import (
	"strconv"
	"strings"

	"gno.land/p/nt/markdown/sanitize/v0"
)

const (
	feedPage    = 20
	homeChanges = 5
	excerptRune = 280
)

// renderChanges shows the deletions and modifications, newest first,
// feedPage at a time. before is the change id the page stops at, or 0 for the
// latest ones.
func renderChanges(before uint64) string {
	var b strings.Builder
	b.WriteString("# Deleted and modified\n\n")
	b.WriteString("Every page here was certified by the witnesses, then certified again once it was gone or " +
		"rewritten. Both versions stay on chain. [Back to Stele](" + realmLink("") + ")\n\n")
	b.WriteString(demoNote)
	size := uint64(changes.Size())
	if size == 0 {
		b.WriteString("No deletion or modification certified yet.\n")
		return b.String()
	}
	end := size
	if before > 0 && before-1 < end {
		end = before - 1
	}
	start := uint64(0)
	if end > feedPage {
		start = end - feedPage
	}
	for i := end; i > start; i-- {
		b.WriteString(renderChange(changes.Get(captureKey(i)).(*Change)))
	}
	if end == 0 {
		b.WriteString("No older change.\n\n")
	}
	if start > 0 {
		b.WriteString("[Older changes](" + realmLink("changes/"+strconv.FormatUint(start+1, 10)) + ")\n")
	}
	return b.String()
}

func renderChange(c *Change) string {
	record := getCapture(c.CaptureID)
	id := strconv.FormatUint(c.CaptureID, 10)
	var b strings.Builder
	b.WriteString("## " + changeLabel(c.Kind) + " · " + windowTime(c.WindowStart) + "\n\n")
	b.WriteString("**Source:** " + sanitize.InlineText(record.URL) + "  \n")
	b.WriteString("**Receipts:** [capture #" + id + "](" + realmLink("receipt/"+id) + ")")
	if record.ListID != 0 {
		b.WriteString(" · watchlist " + sanitize.InlineText(getWatchlist(record.ListID).Name))
	}
	b.WriteString("\n\n")
	b.WriteString("Before, certified " + windowTime(c.PreviousWindow) + ":\n\n")
	b.WriteString(excerpt(getReceipt(c.CaptureID, c.PreviousWindow)))
	if c.Kind == "modified" {
		b.WriteString("After, certified " + windowTime(c.WindowStart) + ":\n\n")
		b.WriteString(excerpt(getReceipt(c.CaptureID, c.WindowStart)))
	}
	return b.String()
}

// renderLatestChanges is the home page section: the latest few changes and a
// link to the feed.
func renderLatestChanges() string {
	var b strings.Builder
	b.WriteString("## Deleted and modified\n\n")
	if changes.Size() == 0 {
		b.WriteString("No deletion or modification certified yet.\n\n")
		return b.String()
	}
	b.WriteString("| When | Change | Source |\n| --- | --- | --- |\n")
	changes.ReverseIterateByOffset(0, homeChanges, func(_ string, value any) bool {
		c := value.(*Change)
		id := strconv.FormatUint(c.CaptureID, 10)
		b.WriteString("| " + windowTime(c.WindowStart) + " | [" + changeLabel(c.Kind) + "](" + realmLink("receipt/"+id) +
			") | " + sanitize.TableCell(getCapture(c.CaptureID).URL) + " |\n")
		return false
	})
	b.WriteString("\n[All changes](" + realmLink("changes") + ")\n\n")
	return b.String()
}

func changeLabel(kind string) string {
	if kind == "deleted" {
		return "Deleted"
	}
	return "Modified"
}

// excerpt quotes the start of a receipt's text, or names its IPFS CID when
// the text is not on chain.
func excerpt(r *Receipt) string {
	if !r.TextOnChain {
		return "The text is on IPFS: `" + textCID(r.TextHash) + "`\n\n"
	}
	text := r.Text
	if runes := []rune(text); len(runes) > excerptRune {
		text = string(runes[:excerptRune]) + "…"
	}
	return quoteText(text) + "\n"
}
