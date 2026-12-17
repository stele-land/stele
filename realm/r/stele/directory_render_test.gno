package stele

import (
	"chain"
	"encoding/hex"
	"strings"
	"testing"

	"gno.land/p/nt/avl/v0"
)

func TestWitnessRecordsAndPages(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	keys := make([][32]byte, 5)
	for i, block := range availableBlocks() {
		keys[i] = blockKey(block)
	}
	first := witnesses[keys[0]]
	first.Operator = "Alice | Bob [x](javascript:1)"
	witnesses[keys[0]] = first
	getCapture(receiptCaptureID).Escrow = 300_001
	testing.IssueCoins(chain.PackageAddress(registrationRealm), chain.NewCoins(chain.NewCoin("ugnot", 300_001)))
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), "", bundle(t, availableBlocks()[:3]))
	setCaptureTime(t, availableWindow+60)
	SubmitAttestation(cross(cur), receiptCaptureID, availableWindow, 2, "1", [32]byte{}, bundle(t, deletedAtAvailableBlocks()[3:4]))

	for i, want := range []WitnessRecord{
		{Receipts: 1, Earned: 100_001, LastCaptureID: 42, LastWindow: availableWindow},
		{Receipts: 1, Earned: 100_000, LastCaptureID: 42, LastWindow: availableWindow},
		{Receipts: 1, Earned: 100_000, LastCaptureID: 42, LastWindow: availableWindow},
		{Dissents: 1},
	} {
		if got := witnessRecords[keys[i]]; got == nil || *got != want {
			t.Fatalf("record %d: %+v, want %+v", i, got, want)
		}
	}
	if witnessRecords[keys[4]] != nil {
		t.Fatal("a witness that did nothing has a record")
	}

	leaving := witnesses[keys[2]]
	leaving.WithdrawAfter = availableWindow + 86400
	witnesses[keys[2]] = leaving
	slashed := witnesses[keys[4]]
	slashed.Operator = "Bob"
	delete(witnesses, keys[4])
	slashedWitnesses[keys[4]] = Slash{Witness: slashed, CaptureID: 42, WindowStart: availableWindow, Reporter: otherWallet, At: availableWindow + 120}
	defer delete(slashedWitnesses, keys[4])

	link := func(i int, name string) string {
		full := hex.EncodeToString(keys[i][:])
		return "[" + name + "](/r/stele/stele:witness/" + full + ") `" + full[:8] + "`"
	}
	list := Render("witnesses")
	for _, want := range []string{
		"| " + link(0, "Alice \\| Bob \\[x\\]\\(javascript:1\\)") + " | Active | 1 | 0 | 0.100001 GNOT |",
		"| " + link(2, "witness") + " | Leaving, bond withdrawable after 1 Dec 2026, 12:00 UTC | 1 | 0 | 0.1 GNOT |",
		"| " + link(3, "witness") + " | Active | 0 | 1 | 0 GNOT |",
		"| " + link(4, "Bob") + " | Slashed | 0 | 0 | 0 GNOT |",
		"bond of 100 GNOT",
	} {
		if !strings.Contains(list, want) {
			t.Fatalf("witnesses lacks %q:\n%s", want, list)
		}
	}
	var order []string
	for _, part := range strings.Split(list, "stele:witness/")[1:] {
		order = append(order, part[:64])
	}
	if len(order) != 5 {
		t.Fatalf("%d witnesses listed:\n%s", len(order), list)
	}
	for i := 1; i < len(order); i++ {
		if order[i-1] >= order[i] {
			t.Fatalf("witnesses are not in key order:\n%s", list)
		}
	}

	page := Render("witness/" + hex.EncodeToString(keys[0][:]))
	for _, want := range []string{
		"# Witness `17aa9dd1`",
		"**Operator:** Alice | Bob \\[x\\]\\(javascript:1\\)  \n**Status:** Active  \n",
		"**Owner:** `" + witnessOwner.String() + "`  \n**Bond:** 100 GNOT",
		"- Receipts signed: 1\n- Dissents filed: 0\n- Earned: 0.100001 GNOT\n" +
			"- Last receipt signed: [capture #42](/r/stele/stele:receipt/42), 30 Nov 2026, 12:00 UTC\n",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("witness page lacks %q:\n%s", want, page)
		}
	}
	if strings.Contains(page, "## Slashed") {
		t.Fatalf("active witness shown as slashed:\n%s", page)
	}
	page = Render("witness/" + hex.EncodeToString(keys[4][:]))
	for _, want := range []string{
		"**Operator:** Bob  \n**Status:** Slashed  \n",
		"## Slashed\n\nIt signed two versions of [capture #42](/r/stele/stele:receipt/42) in the window of 30 Nov 2026, 12:00 UTC. " +
			"Reported by `" + otherWallet.String() + "` on 30 Nov 2026, 12:02 UTC. Its bond of 100 GNOT was confiscated.",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("slashed page lacks %q:\n%s", want, page)
		}
	}
	if strings.Contains(page, "Last receipt signed") {
		t.Fatalf("slashed page:\n%s", page)
	}
	if page := Render("witness/" + strings.Repeat("ab", 32)); !strings.Contains(page, "This key is not a witness.") {
		t.Fatalf("unknown key:\n%s", page)
	}
	for _, path := range []string{"witness/abc", "witness/" + strings.Repeat("ab", 31), "witness/" + strings.Repeat("zz", 32)} {
		if !strings.HasPrefix(Render(path), "# Not found") {
			t.Fatalf("%q: %s", path, Render(path))
		}
	}
	if receipt := Render("receipt/42"); !strings.Contains(receipt, "- Signed by "+link(0, "Alice | Bob \\[x\\]\\(javascript:1\\)")+", ") {
		t.Fatalf("receipt page does not link its signers:\n%s", receipt)
	}
}

func TestRenderWitnessesWithoutWitnesses(t *testing.T) {
	oldWitnesses, oldSlashed := witnesses, slashedWitnesses
	defer func() { witnesses, slashedWitnesses = oldWitnesses, oldSlashed }()
	witnesses, slashedWitnesses = make(map[[32]byte]Witness), make(map[[32]byte]Slash)
	if page := Render("witnesses"); !strings.Contains(page, "No witness yet.") {
		t.Fatalf("page:\n%s", page)
	}
}

func TestRenderWatchlists(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	oldLists := watchlists
	defer func() { watchlists = oldLists }()
	watchlists = avl.NewTree()
	if page := Render("lists"); !strings.Contains(page, "No watchlist yet.") {
		t.Fatalf("empty lists:\n%s", page)
	}
	watchlists.Set(captureKey(1), &Watchlist{ID: 1, Name: "Terms | *x*", Creator: otherWallet, EveryMinutes: 60, Pot: 1_250_000,
		Pages: []uint64{receiptCaptureID}, Accounts: []string{"jack_"}})
	watchlists.Set(captureKey(2), &Watchlist{ID: 2, Name: "Daily", EveryMinutes: 1440, Pages: []uint64{43}})
	getCapture(receiptCaptureID).ListID = 1
	testing.IssueCoins(chain.PackageAddress(registrationRealm), chain.NewCoins(chain.NewCoin("ugnot", 2*minCapturePrice)))
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), availableText, bundle(t, availableBlocks()[:3]))
	setCaptureTime(t, deletedWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 2, "1", [32]byte{}, "", bundle(t, deletedBlocks(t)))
	addChange(43,
		&Receipt{WindowStart: 600, Status: 1, NormVersion: "1", TextHash: sha256Sum("a"), Text: "a", TextOnChain: true},
		&Receipt{WindowStart: 900, Status: 2, NormVersion: "1"})
	getCapture(43).ListID = 2

	lists := Render("lists")
	for _, want := range []string{
		"| [Daily](/r/stele/stele:list/2) | 1 | 0 | 1 day | 0 GNOT |\n| [Terms \\| \\*x\\*](/r/stele/stele:list/1) | 1 | 1 | 1 hour | 0.75 GNOT |\n",
	} {
		if !strings.Contains(lists, want) {
			t.Fatalf("lists lacks %q:\n%s", want, lists)
		}
	}
	page := Render("list/1")
	for _, want := range []string{
		"# Terms | \\*x\\*\n\nWatchlist #1, created by `" + otherWallet.String() + "`.",
		"**Checked every:** 1 hour  \n**Pot:** 0.75 GNOT, enough for 3 more receipts. Anyone can add to it with `Fund(1)`.",
		"| [#42](/r/stele/stele:receipt/42) | Deleted · 1 Dec 2026, 12:00 UTC | https://example\\.com/tva |",
		"## X accounts\n\n- @jack\\_\n",
		"## Deleted and modified\n\n| When | Change | Source |\n| --- | --- | --- |\n| 1 Dec 2026, 12:00 UTC | [Deleted](/r/stele/stele:receipt/42) | https://example\\.com/tva |\n",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("list page lacks %q:\n%s", want, page)
		}
	}
	if strings.Contains(page, "example\\.com/43") {
		t.Fatalf("list 1 shows a change of list 2:\n%s", page)
	}
	if page := Render("list/2"); !strings.Contains(page, "receipt/43") || strings.Contains(page, "## X accounts") {
		t.Fatalf("list 2:\n%s", page)
	}
	watchlists.Set(captureKey(3), &Watchlist{ID: 3, Name: "Empty", EveryMinutes: 90})
	if page := Render("list/3"); !strings.Contains(page, "No page in this list.") || !strings.Contains(page, "No deletion or modification among the latest changes.") ||
		!strings.Contains(page, "**Checked every:** 90 minutes") {
		t.Fatalf("list 3:\n%s", page)
	}
	if page := Render("list/9"); !strings.Contains(page, "This watchlist does not exist.") {
		t.Fatalf("missing list:\n%s", page)
	}
	if !strings.HasPrefix(Render("list/x"), "# Not found") {
		t.Fatal("list/x is a page")
	}
	home := Render("")
	if !strings.Contains(home, "[Witnesses](/r/stele/stele:witnesses) · [Watchlists](/r/stele/stele:lists) · [Deleted and modified](/r/stele/stele:changes)") {
		t.Fatalf("home:\n%s", home)
	}
}

func TestRenderListChangesStopsAtTen(t *testing.T) {
	defer resetCaptures()()
	oldLists, oldReceipts := watchlists, receipts
	defer func() { watchlists, receipts = oldLists, oldReceipts }()
	watchlists, receipts = avl.NewTree(), avl.NewTree()
	watchlists.Set(captureKey(1), &Watchlist{ID: 1, Name: "Many", EveryMinutes: 60})
	for id := uint64(1); id <= 12; id++ {
		addChange(id,
			&Receipt{WindowStart: 600, Status: 1, NormVersion: "1", TextHash: sha256Sum("a"), Text: "a", TextOnChain: true},
			&Receipt{WindowStart: 900, Status: 2, NormVersion: "1"})
		getCapture(id).ListID = 1
	}
	page := Render("list/1")
	if strings.Count(page, "| [Deleted](") != listChanges || strings.Count(page, "| When |") != 1 || !strings.Contains(page, "receipt/12)") || strings.Contains(page, "receipt/2)") {
		t.Fatalf("page:\n%s", page)
	}
}

func TestFormatHelpers(t *testing.T) {
	for in, want := range map[int64]string{0: "0 GNOT", 1: "0.000001 GNOT", 1_250_000: "1.25 GNOT", 100_000_000: "100 GNOT", 250_000: "0.25 GNOT"} {
		if got := gnot(in); got != want {
			t.Fatalf("gnot(%d) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[int]string{5: "5 minutes", 60: "1 hour", 120: "2 hours", 90: "90 minutes", 1440: "1 day", 10080: "7 days"} {
		if got := interval(in); got != want {
			t.Fatalf("interval(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestRenderListsShowsTheLatest(t *testing.T) {
	oldLists := watchlists
	defer func() { watchlists = oldLists }()
	watchlists = avl.NewTree()
	for id := uint64(1); id <= listsPage; id++ {
		watchlists.Set(captureKey(id), &Watchlist{ID: id, Name: "List", EveryMinutes: 60})
	}
	if page := Render("lists"); strings.Contains(page, "Only the latest") || strings.Count(page, "](/r/stele/stele:list/") != listsPage {
		t.Fatalf("page:\n%s", page)
	}
	watchlists.Set(captureKey(listsPage+1), &Watchlist{ID: listsPage + 1, Name: "List", EveryMinutes: 60})
	page := Render("lists")
	if !strings.Contains(page, "Only the latest 50 lists are shown.") || strings.Contains(page, "stele:list/1)") ||
		!strings.Contains(page, "stele:list/51)") {
		t.Fatalf("page:\n%s", page)
	}
}
