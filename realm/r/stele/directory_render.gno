package stele

import (
	"encoding/hex"
	"sort"
	"strconv"
	"strings"

	"gno.land/p/nt/markdown/sanitize/v0"
)

const (
	listsPage       = 50
	listChanges     = 10
	listChangesScan = 200
)

func renderLists() string {
	var b strings.Builder
	b.WriteString("# Watchlists\n\n")
	b.WriteString("A watchlist checks its pages on a schedule. Its pot pays the witnesses of each certified receipt, " +
		"and anyone can add to it with `Fund`. [Back to Stele](" + realmLink("") + ")\n\n")
	if watchlists.Size() == 0 {
		b.WriteString("No watchlist yet.\n")
		return b.String()
	}
	b.WriteString("| List | Pages | Accounts | Checked every | Pot |\n| --- | --- | --- | --- | --- |\n")
	watchlists.ReverseIterateByOffset(0, listsPage, func(_ string, value any) bool {
		list := value.(*Watchlist)
		id := strconv.FormatUint(list.ID, 10)
		b.WriteString("| [" + sanitize.TableCell(list.Name) + "](" + realmLink("list/"+id) + ") | " +
			strconv.Itoa(len(list.Pages)) + " | " + strconv.Itoa(len(list.Accounts)) + " | " +
			interval(list.EveryMinutes) + " | " + gnot(list.Pot) + " |\n")
		return false
	})
	if watchlists.Size() > listsPage {
		b.WriteString("\nOnly the latest " + strconv.Itoa(listsPage) + " lists are shown. `GetWatchlist` reads any of them.\n")
	}
	return b.String()
}

func renderList(id uint64) string {
	list, ok := watchlists.Get(captureKey(id)).(*Watchlist)
	if !ok {
		return "# Watchlist #" + strconv.FormatUint(id, 10) + "\n\nThis watchlist does not exist. [All watchlists](" + realmLink("lists") + ")\n"
	}
	var b strings.Builder
	b.WriteString("# " + sanitize.InlineText(list.Name) + "\n\n")
	b.WriteString("Watchlist #" + strconv.FormatUint(id, 10) + ", created by `" + list.Creator.String() + "`. [All watchlists](" + realmLink("lists") + ")\n\n")
	b.WriteString("**Checked every:** " + interval(list.EveryMinutes) + "  \n")
	b.WriteString("**Pot:** " + gnot(list.Pot) + ", enough for " + strconv.FormatInt(list.Pot/minCapturePrice, 10) +
		" more receipts. Anyone can add to it with `Fund(" + strconv.FormatUint(id, 10) + ")`.\n\n")

	b.WriteString("## Pages\n\n")
	if len(list.Pages) == 0 {
		b.WriteString("No page in this list.\n\n")
	} else {
		b.WriteString("| Capture | Status | Source |\n| --- | --- | --- |\n")
		for _, captureID := range list.Pages {
			record := getCapture(captureID)
			cid := strconv.FormatUint(captureID, 10)
			b.WriteString("| [#" + cid + "](" + realmLink("receipt/"+cid) + ") | " + captureStatus(record) + " | " + sanitize.TableCell(record.URL) + " |\n")
		}
		b.WriteString("\n")
	}
	if len(list.Accounts) > 0 {
		b.WriteString("## X accounts\n\n")
		for _, handle := range list.Accounts {
			b.WriteString("- @" + sanitize.InlineText(handle) + "\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("## Deleted and modified\n\n")
	found := 0
	changes.ReverseIterateByOffset(0, listChangesScan, func(_ string, value any) bool {
		c := value.(*Change)
		record := getCapture(c.CaptureID)
		if record.ListID != id {
			return false
		}
		if found == 0 {
			b.WriteString("| When | Change | Source |\n| --- | --- | --- |\n")
		}
		cid := strconv.FormatUint(c.CaptureID, 10)
		b.WriteString("| " + windowTime(c.WindowStart) + " | [" + changeLabel(c.Kind) + "](" + realmLink("receipt/"+cid) +
			") | " + sanitize.TableCell(record.URL) + " |\n")
		found++
		return found == listChanges
	})
	if found == 0 {
		b.WriteString("No deletion or modification among the latest changes.\n")
	}
	return b.String()
}

// witnessKeys lists the registered and the slashed witness keys, in key
// order. A slash removes the registration, and a slashed key cannot register
// again, so no key is in both.
func witnessKeys() [][32]byte {
	var hexKeys []string
	for key := range witnesses {
		hexKeys = append(hexKeys, hex.EncodeToString(key[:]))
	}
	for key := range slashedWitnesses {
		hexKeys = append(hexKeys, hex.EncodeToString(key[:]))
	}
	sort.Strings(hexKeys)
	keys := make([][32]byte, len(hexKeys))
	for i, h := range hexKeys {
		raw, _ := hex.DecodeString(h)
		copy(keys[i][:], raw)
	}
	return keys
}

func renderWitnesses() string {
	var b strings.Builder
	b.WriteString("# Witnesses\n\n")
	b.WriteString("Each witness deposits a bond of " + gnot(witnessBond) + ". It loses it if it signs two versions of the " +
		"same window. A receipt needs " + strconv.Itoa(quorumK) + " of " + strconv.Itoa(quorumN) + " signatures. [Back to Stele](" + realmLink("") + ")\n\n")
	b.WriteString(demoNote)
	keys := witnessKeys()
	if len(keys) == 0 {
		b.WriteString("No witness yet.\n")
		return b.String()
	}
	b.WriteString("| Witness | Status | Receipts signed | Dissents | Earned |\n| --- | --- | --- | --- | --- |\n")
	for _, key := range keys {
		record := witnessRecords[key]
		if record == nil {
			record = &WitnessRecord{}
		}
		b.WriteString("| " + witnessLink(key, sanitize.TableCell) + " | " + witnessStatus(key) + " | " + strconv.Itoa(record.Receipts) + " | " +
			strconv.Itoa(record.Dissents) + " | " + gnot(record.Earned) + " |\n")
	}
	return b.String()
}

func renderWitness(key [32]byte) string {
	w, registered := witnesses[key]
	slash, slashed := slashedWitnesses[key]
	short := hex.EncodeToString(key[:4])
	if !registered && !slashed {
		return "# Witness `" + short + "`\n\nThis key is not a witness. [All witnesses](" + realmLink("witnesses") + ")\n"
	}
	if slashed {
		w = slash.Witness
	}
	var b strings.Builder
	b.WriteString("# Witness `" + short + "`\n\n")
	b.WriteString("[All witnesses](" + realmLink("witnesses") + ")\n\n")
	b.WriteString("**Operator:** " + sanitize.InlineText(operatorName(w)) + "  \n")
	b.WriteString("**Status:** " + witnessStatus(key) + "  \n")
	b.WriteString("**Public key:** `" + hex.EncodeToString(key[:]) + "`  \n")
	b.WriteString("**Owner:** `" + w.Owner.String() + "`  \n")
	b.WriteString("**Bond:** " + gnot(w.Bond) + "\n\n")

	b.WriteString("## Record\n\n")
	record := witnessRecords[key]
	if record == nil {
		record = &WitnessRecord{}
	}
	b.WriteString("- Receipts signed: " + strconv.Itoa(record.Receipts) + "\n")
	b.WriteString("- Dissents filed: " + strconv.Itoa(record.Dissents) + "\n")
	b.WriteString("- Earned: " + gnot(record.Earned) + "\n")
	if record.LastWindow != 0 {
		cid := strconv.FormatUint(record.LastCaptureID, 10)
		b.WriteString("- Last receipt signed: [capture #" + cid + "](" + realmLink("receipt/"+cid) + "), " + windowTime(record.LastWindow) + "\n")
	}
	b.WriteString("\n")

	if slashed {
		cid := strconv.FormatUint(slash.CaptureID, 10)
		b.WriteString("## Slashed\n\n")
		b.WriteString("It signed two versions of [capture #" + cid + "](" + realmLink("receipt/"+cid) + ") in the window of " +
			windowTime(slash.WindowStart) + ". Reported by `" + slash.Reporter.String() + "` on " + windowTime(slash.At) +
			". Its bond of " + gnot(slash.Witness.Bond) + " was confiscated.\n")
	}
	return b.String()
}

func witnessStatus(key [32]byte) string {
	if _, slashed := slashedWitnesses[key]; slashed {
		return "Slashed"
	}
	w := witnesses[key]
	if w.WithdrawAfter != 0 {
		return "Leaving, bond withdrawable after " + windowTime(w.WithdrawAfter)
	}
	return "Active"
}

func operatorName(w Witness) string {
	if w.Operator == "" {
		return "witness"
	}
	return w.Operator
}

// witnessLink names a witness by its operator and the start of its key, and
// links to its page.
func witnessLink(key [32]byte, escapeLabel func(string) string) string {
	w, ok := witnesses[key]
	if slash, slashed := slashedWitnesses[key]; slashed {
		w, ok = slash.Witness, true
	}
	name := "witness"
	if ok {
		name = operatorName(w)
	}
	return "[" + escapeLabel(name) + "](" + realmLink("witness/"+hex.EncodeToString(key[:])) + ") `" + hex.EncodeToString(key[:4]) + "`"
}

func interval(minutes int) string {
	switch {
	case minutes%(24*60) == 0:
		return plural(minutes/(24*60), "day")
	case minutes%60 == 0:
		return plural(minutes/60, "hour")
	}
	return plural(minutes, "minute")
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}

// gnot formats an amount of ugnot in GNOT, without trailing zeros.
func gnot(ugnot int64) string {
	whole := strconv.FormatInt(ugnot/1_000_000, 10)
	frac := strings.TrimRight(strconv.FormatInt(1_000_000+ugnot%1_000_000, 10)[1:], "0")
	if frac == "" {
		return whole + " GNOT"
	}
	return whole + "." + frac + " GNOT"
}
