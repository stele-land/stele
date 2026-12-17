package stele

import (
	"chain"
	"strings"
	"testing"

	"gno.land/p/nt/avl/v0"
)

func setChainID(id string) {
	ctx := testing.GetContext()
	ctx.ChainID = id
	testing.SetContext(ctx)
}

func payFor(targets int) {
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", minCapturePrice*int64(targets))))
}

func resetWatchlists() func() {
	oldCaptures, oldLists := captures, watchlists
	captures, watchlists = avl.NewTree(), avl.NewTree()
	return func() { captures, watchlists = oldCaptures, oldLists }
}

func TestCreateWatchlistOpensPageCaptures(cur realm, t *testing.T) {
	defer resetWatchlists()()
	testing.SetOriginCaller(witnessOwner)
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 3*minCapturePrice+7)))
	setCaptureTime(t, 1796040001)

	targets := "https://example.com/a\r\n\nhttps://X.com/Some_Account/\nhttp://example.com/b\n"
	if id := CreateWatchlist(cross(cur), "Terms", targets, 60); id != 1 {
		t.Fatalf("first watchlist id %d, want 1", id)
	}
	want := "1 page 60 1796040300 0 0 - - https://example.com/a\n" +
		"2 page 60 1796040300 0 0 - - http://example.com/b\n"
	if got := Captures(0, 100); got != want {
		t.Fatalf("Captures:\n%s\nwant:\n%s", got, want)
	}
	list, ok := GetWatchlist(1)
	if !ok || list.Name != "Terms" || list.Creator != witnessOwner || list.EveryMinutes != 60 || list.Pot != 3*minCapturePrice+7 {
		t.Fatalf("watchlist: %+v", list)
	}
	if len(list.Pages) != 2 || list.Pages[0] != 1 || list.Pages[1] != 2 {
		t.Fatalf("pages: %v", list.Pages)
	}
	if len(list.Accounts) != 1 || list.Accounts[0] != "some_account" {
		t.Fatalf("accounts: %v", list.Accounts)
	}
	for _, id := range list.Pages {
		record := getCapture(id)
		if record.ListID != 1 || record.Escrow != 0 || record.Requester != witnessOwner {
			t.Fatalf("capture %d: %+v", id, record)
		}
	}

	list.Pages[0] = 99
	list.Accounts[0] = "changed"
	if again, _ := GetWatchlist(1); again.Pages[0] != 1 || again.Accounts[0] != "some_account" {
		t.Fatal("GetWatchlist returned the realm's slices")
	}

	payFor(1)
	if id := CreateWatchlist(cross(cur), "Accounts only", "https://x.com/other", 1440); id != 2 {
		t.Fatalf("second watchlist id %d, want 2", id)
	}
	if captures.Size() != 2 {
		t.Fatal("an account target opened a capture")
	}
	if _, ok := GetWatchlist(3); ok {
		t.Fatal("GetWatchlist found a missing watchlist")
	}
}

func TestCreateWatchlistRejectsInvalidCalls(cur realm, t *testing.T) {
	defer resetWatchlists()()
	testing.SetOriginCaller(witnessOwner)
	page := "https://example.com/a"

	for _, payment := range []chain.Coins{
		nil,
		chain.NewCoins(chain.NewCoin("ugnot", 2*minCapturePrice-1)),
		chain.NewCoins(chain.NewCoin("uatom", 2*minCapturePrice)),
		chain.NewCoins(chain.NewCoin("ugnot", 2*minCapturePrice), chain.NewCoin("uatom", 1)),
	} {
		testing.SetOriginSend(payment)
		requireWitnessAbort(t, revive(func() {
			CreateWatchlist(cross(cur), "Terms", page+"\nhttps://x.com/a", 60)
		}), "send at least the minimum capture price in ugnot for each target")
	}
	payFor(2)
	CreateWatchlist(cross(cur), "Terms", page+"\nhttps://x.com/a", 60)
	captures, watchlists = avl.NewTree(), avl.NewTree()

	for name, reason := range map[string]string{
		"":                      "name must be valid UTF-8 and 1 to 64 bytes",
		strings.Repeat("a", 65): "name must be valid UTF-8 and 1 to 64 bytes",
		"\xff":                  "name must be valid UTF-8 and 1 to 64 bytes",
		"a\nb":                  "name must not contain control characters",
	} {
		requireWitnessAbort(t, revive(func() { CreateWatchlist(cross(cur), name, page, 60) }), reason)
	}
	CreateWatchlist(cross(cur), strings.Repeat("é", 32), page, 60)
	captures, watchlists = avl.NewTree(), avl.NewTree()

	setChainID("test5")
	for _, every := range []int{0, 5, 55, 59, 61, 10085, -60} {
		requireWitnessAbort(t, revive(func() {
			CreateWatchlist(cross(cur), "Terms", page, every)
		}), "everyMinutes must be a multiple of 5 between 60 and 10080")
	}
	CreateWatchlist(cross(cur), "Terms", page, 60)
	CreateWatchlist(cross(cur), "Terms", page, 10080)
	captures, watchlists = avl.NewTree(), avl.NewTree()

	setChainID(localChainID)
	for _, every := range []int{0, 4, 7, 10085} {
		requireWitnessAbort(t, revive(func() {
			CreateWatchlist(cross(cur), "Terms", page, every)
		}), "everyMinutes must be a multiple of 5 between 5 and 10080")
	}
	CreateWatchlist(cross(cur), "Terms", page, 5)
	captures, watchlists = avl.NewTree(), avl.NewTree()

	var tooMany []string
	for i := 0; i <= maxWatchlistTargets; i++ {
		tooMany = append(tooMany, page+strings.Repeat("a", i))
	}
	for targets, reason := range map[string]string{
		"":                                         "a watchlist needs at least one target",
		"\n\r\n":                                   "a watchlist needs at least one target",
		strings.Join(tooMany, "\n"):                "a watchlist has at most 20 targets",
		page + "\n" + page:                         "duplicate target \"https://example.com/a\"",
		"https://x.com/a\nhttps://x.com/A/":        "duplicate target \"https://x.com/A/\"",
		"ftp://example.com/a":                      "url must be an absolute http or https URL",
		"https://example.com/a b":                  "url must not contain whitespace or control characters",
		"https://x.com/a/status/1":                 "an X target must be an account, https://x.com/<handle>",
		"https://twitter.com/a":                    "an X target must be an account, https://x.com/<handle>",
		"https://mobile.x.com/a":                   "an X target must be an account, https://x.com/<handle>",
		"https://x.com/a?lang=en":                  "an X target must be an account, https://x.com/<handle>",
		"https://x.com/" + strings.Repeat("a", 16): "an X target must be an account, https://x.com/<handle>",
	} {
		requireWitnessAbort(t, revive(func() { CreateWatchlist(cross(cur), "Terms", targets, 60) }), reason)
	}
	payFor(maxWatchlistTargets)
	CreateWatchlist(cross(cur), "Terms", strings.Join(tooMany[:maxWatchlistTargets], "\n"), 60)
	captures, watchlists = avl.NewTree(), avl.NewTree()

	payFor(1)
	testing.SetRealm(testing.NewCodeRealm("gno.land/r/test/another"))
	requireWitnessAbort(t, revive(func() {
		CreateWatchlist(cross(cur), "Terms", page, 60)
	}), "watchlist creation requires a direct wallet call")
	if watchlists.Size() != 0 || captures.Size() != 0 {
		t.Fatal("an invalid call created a watchlist")
	}
}

func TestFundAddsToThePot(cur realm, t *testing.T) {
	defer resetWatchlists()()
	testing.SetOriginCaller(witnessOwner)
	payFor(1)
	CreateWatchlist(cross(cur), "Terms", "https://example.com/a", 60)

	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 1_000)))
	Fund(cross(cur), 1)
	testing.SetOriginCaller(otherWallet)
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 1)))
	Fund(cross(cur), 1)
	if list, _ := GetWatchlist(1); list.Pot != minCapturePrice+1_001 {
		t.Fatalf("pot %d, want price + 1001", list.Pot)
	}

	for _, payment := range []chain.Coins{
		nil,
		chain.NewCoins(chain.NewCoin("uatom", 1_000)),
		chain.NewCoins(chain.NewCoin("ugnot", 1_000), chain.NewCoin("uatom", 1)),
	} {
		testing.SetOriginSend(payment)
		requireWitnessAbort(t, revive(func() { Fund(cross(cur), 1) }), "send a positive amount of ugnot")
	}
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 1_000)))
	requireWitnessAbort(t, revive(func() { Fund(cross(cur), 2) }), "unknown watchlist")
	testing.SetRealm(testing.NewCodeRealm("gno.land/r/test/another"))
	requireWitnessAbort(t, revive(func() { Fund(cross(cur), 1) }), "funding requires a direct wallet call")
	if list, _ := GetWatchlist(1); list.Pot != minCapturePrice+1_001 {
		t.Fatalf("a rejected call changed the pot to %d", list.Pot)
	}
}

func TestPotPaysEachReceiptWhileItLasts(cur realm, t *testing.T) {
	defer setupReceipts(cur, t, "page")()
	owners := payOwners(t, 5, 2*minCapturePrice-1)
	record := getCapture(receiptCaptureID)
	record.Escrow = 0
	oldLists := watchlists
	defer func() { watchlists = oldLists }()
	watchlists = avl.NewTree()
	watchlists.Set(captureKey(7), &Watchlist{ID: 7, Pot: 2*minCapturePrice - 1})
	record.ListID = 7

	before := balances(owners)
	setCaptureTime(t, availableWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, availableWindow, 1, "1", availableHash(), "", bundle(t, availableBlocks()[:4]))
	paid := balances(owners)
	want := []int64{62_500, 62_500, 62_500, 62_500, 0}
	for i := range owners {
		if paid[i]-before[i] != want[i] {
			t.Fatalf("owner %d got %d, want %d", i, paid[i]-before[i], want[i])
		}
	}
	if list, _ := GetWatchlist(7); list.Pot != minCapturePrice-1 || record.Escrow != 0 {
		t.Fatalf("pot %d and escrow %d after the first receipt", list.Pot, record.Escrow)
	}

	setCaptureTime(t, deletedWindow)
	SubmitReceipt(cross(cur), receiptCaptureID, deletedWindow, 2, "1", [32]byte{}, "", bundle(t, deletedBlocks(t)))
	after := balances(owners)
	for i := range owners {
		if after[i] != paid[i] {
			t.Fatalf("owner %d was paid from a pot below the receipt price", i)
		}
	}
	if list, _ := GetWatchlist(7); list.Pot != minCapturePrice-1 {
		t.Fatalf("pot %d after an unpaid receipt", list.Pot)
	}
}
