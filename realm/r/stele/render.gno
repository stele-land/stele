package stele

import (
	"encoding/base32"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"chain/runtime/unsafe"

	"gno.land/p/nt/markdown/sanitize/v0"
)

const (
	homeCaptures   = 20
	renderReceipts = 50
	demoNote       = "> Witnesses are run by the Stele team for this demo. Independent operators come next.\n\n"
)

// selfPath is the deployed realm path, used for links and the verify command.
var selfPath string

func init() {
	selfPath = unsafe.CurrentRealm().PkgPath()
}

// Render shows the home page, one page per capture at "receipt/<id>", the
// feed of deleted and modified pages at "changes", the watchlists at "lists"
// and "list/<id>", and the witnesses at "witnesses" and "witness/<key hex>".
func Render(path string) string {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	path = strings.Trim(path, "/")
	if path == "" {
		return renderHome()
	}
	if path == "changes" {
		return renderChanges(0)
	}
	if raw, ok := strings.CutPrefix(path, "changes/"); ok {
		if before, err := strconv.ParseUint(raw, 10, 64); err == nil && before > 0 {
			return renderChanges(before)
		}
	}
	switch path {
	case "lists":
		return renderLists()
	case "witnesses":
		return renderWitnesses()
	}
	if raw, ok := strings.CutPrefix(path, "list/"); ok {
		if id, err := strconv.ParseUint(raw, 10, 64); err == nil {
			return renderList(id)
		}
	}
	if raw, ok := strings.CutPrefix(path, "witness/"); ok {
		if key, err := hex.DecodeString(raw); err == nil && len(key) == 32 {
			var k [32]byte
			copy(k[:], key)
			return renderWitness(k)
		}
	}
	if raw, ok := strings.CutPrefix(path, "receipt/"); ok {
		if id, err := strconv.ParseUint(raw, 10, 64); err == nil {
			return renderCapture(id)
		}
	}
	return "# Not found\n\nThis page does not exist. [Back to Stele](" + realmLink("") + ")\n"
}

func renderHome() string {
	var b strings.Builder
	b.WriteString("# Stele\n\n")
	b.WriteString("Public memory for what gets deleted. Independent witnesses certify together, " +
		strconv.Itoa(quorumK) + " of " + strconv.Itoa(quorumN) +
		", what a web page or an X post said. The receipt stays here after the author deletes or rewrites it.\n\n")
	b.WriteString(demoNote)
	b.WriteString("Active witnesses: " + strconv.Itoa(activeWitnessCount) + " of " + strconv.Itoa(quorumN) + ". " +
		"[Witnesses](" + realmLink("witnesses") + ") · [Watchlists](" + realmLink("lists") + ") · [Deleted and modified](" + realmLink("changes") + ")\n\n")
	b.WriteString(renderLatestChanges())
	b.WriteString("## Latest captures\n\n")
	if captures.Size() == 0 {
		b.WriteString("No capture yet.\n")
		return b.String()
	}
	b.WriteString("| ID | Status | Source |\n| --- | --- | --- |\n")
	captures.ReverseIterateByOffset(0, homeCaptures, func(_ string, value any) bool {
		record := value.(*CaptureRecord)
		id := strconv.FormatUint(record.ID, 10)
		b.WriteString("| [#" + id + "](" + realmLink("receipt/"+id) + ") | " + captureStatus(record) + " | " + sanitize.TableCell(record.URL) + " |\n")
		return false
	})
	return b.String()
}

func renderCapture(id uint64) string {
	record, ok := captures.Get(captureKey(id)).(*CaptureRecord)
	if !ok {
		return "# Capture #" + strconv.FormatUint(id, 10) + "\n\nThis capture does not exist. [Back to Stele](" + realmLink("") + ")\n"
	}
	var list []*Receipt
	if tree := captureReceipts(id, false); tree != nil {
		tree.ReverseIterateByOffset(0, renderReceipts, func(_ string, value any) bool {
			list = append([]*Receipt{value.(*Receipt)}, list...)
			return false
		})
	}

	var b strings.Builder
	b.WriteString("# Capture #" + strconv.FormatUint(id, 10) + "\n\n")
	b.WriteString(demoNote)
	b.WriteString("**Source:** " + sanitize.InlineText(record.URL) + "  \n")
	b.WriteString("**Status:** " + captureStatus(record) + "  \n")
	b.WriteString("**First window:** " + windowTime(record.StartWindow) + "\n\n")

	b.WriteString("## What it said\n\n")
	b.WriteString(renderLastText(id, record))

	b.WriteString("## History\n\n")
	if len(list) == 0 {
		b.WriteString("No certified receipt yet. Witnesses check the page from the first window.\n\n")
	}
	if tree := captureReceipts(id, false); tree != nil && tree.Size() > len(list) {
		b.WriteString("Only the latest " + strconv.Itoa(len(list)) + " receipts are shown. `Receipts` lists all of them.\n\n")
	}
	for _, r := range list {
		b.WriteString(renderReceipt(r))
	}

	b.WriteString("## Verify it yourself\n\n")
	b.WriteString("Check the signatures and the text without trusting Stele:\n\n")
	b.WriteString("```\npython3 docs/verify.py --realm " + selfPath + " --capture " + strconv.FormatUint(id, 10) + "\n```\n")
	return b.String()
}

// renderLastText shows the latest certified text, even after a deletion and
// beyond the receipts shown in the history.
func renderLastText(id uint64, record *CaptureRecord) string {
	if record.LastTextWindow == 0 {
		return "No text certified yet.\n\n"
	}
	r := getReceipt(id, record.LastTextWindow)
	intro := ""
	if record.LastWindow != record.LastTextWindow {
		intro = "Last certified text, before " + goneReason(record.LastStatus) + ":\n\n"
	}
	if r.TextOnChain {
		return intro + quoteText(r.Text) + "\n"
	}
	return intro + "The text is on IPFS: `" + textCID(r.TextHash) + "`\n\n"
}

func renderReceipt(r *Receipt) string {
	var b strings.Builder
	b.WriteString("### " + windowTime(r.WindowStart) + " · " + statusLabel(r.Status) + "\n\n")
	b.WriteString("- Signed by " + witnessNames(r.Attestations) + "\n")
	if r.Status == statusAvailable {
		where := "on IPFS as `" + textCID(r.TextHash) + "`"
		if r.TextOnChain {
			where = "on chain"
		}
		b.WriteString("- Text hash `" + hex.EncodeToString(r.TextHash[:]) + "`, text " + where + "\n")
	}
	b.WriteString("- Normalization version " + sanitize.InlineCode(r.NormVersion) + "\n")
	for _, d := range r.Dissents {
		saw := strings.ToLower(statusLabel(d.Status))
		if d.Status == statusAvailable {
			saw = "a text with hash `" + hex.EncodeToString(d.TextHash[:8]) + "…`"
		}
		if d.NormVersion != r.NormVersion {
			saw += " (normalization " + sanitize.InlineCode(d.NormVersion) + ")"
		}
		b.WriteString("- Dissent: " + witnessNames(d.Attestation) + " saw " + saw + "\n")
	}
	b.WriteString("\n")
	return b.String()
}

func captureStatus(record *CaptureRecord) string {
	if record.LastWindow == 0 {
		return "Waiting for witnesses"
	}
	return statusLabel(record.LastStatus) + " · " + windowTime(record.LastWindow)
}

func goneReason(status uint8) string {
	if status == statusAccountUnavailable {
		return "the account became unavailable"
	}
	return "it was " + strings.ToLower(statusLabel(status))
}

func statusLabel(status uint8) string {
	switch status {
	case 1:
		return "Available"
	case 2:
		return "Deleted"
	case 3:
		return "Account unavailable"
	}
	return "Unknown"
}

// witnessNames lists the operators of a run of 96-byte attestation blocks,
// with the start of each key.
func witnessNames(attestations []byte) string {
	var names []string
	for i := 0; i+96 <= len(attestations); i += 96 {
		var key [32]byte
		copy(key[:], attestations[i:i+32])
		names = append(names, witnessLink(key, sanitize.InlineText))
	}
	return strings.Join(names, ", ")
}

func windowTime(unix int64) string {
	return time.Unix(unix, 0).UTC().Format("2 Jan 2006, 15:04 UTC")
}

// textCID is the IPFS CIDv1 (raw, sha2-256) of a text, from its hash.
func textCID(hash [32]byte) string {
	raw := append([]byte{0x01, 0x55, 0x12, 0x20}, hash[:]...)
	return "b" + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw))
}

func realmLink(page string) string {
	link := strings.TrimPrefix(selfPath, "gno.land")
	if page != "" {
		link += ":" + page
	}
	return link
}

// quoteText quotes a captured text line by line, escaped so that it reads
// literally: no link, heading or HTML from the page is rendered.
func quoteText(text string) string {
	var b strings.Builder
	for _, line := range strings.Split(sanitize.NormalizeBreaks(text), "\n") {
		if line = sanitize.InlineText(line); line == "" {
			b.WriteString(">\n")
			continue
		}
		// InlineText leaves the table and setext heading markers.
		line = strings.ReplaceAll(line, "|", `\|`)
		if trimmed := strings.TrimLeft(line, " "); strings.HasPrefix(trimmed, "=") {
			line = `\` + trimmed
		}
		b.WriteString("> " + line + "  \n")
	}
	return b.String()
}
