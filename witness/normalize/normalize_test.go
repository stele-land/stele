package normalize

import (
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestVersionMatchesContract(t *testing.T) {
	if Version != "1" {
		t.Fatalf("Version = %q; the contract test vectors sign normVersion \"1\"", Version)
	}
}

func TestText(t *testing.T) {
	cases := map[string]string{
		"  a\n\n b\t c  ":     "a b c",
		"e\u0301":             "é",
		"a\u00a0b\u200bc":     "a b c",
		"\ufeffa":             "a",
		"":                    "",
		"\n \t":               "",
		"déjà\r\nvu  \u3000x": "déjà vu x",
	}
	for in, want := range cases {
		if got := Text(in); got != want {
			t.Errorf("Text(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestContractTextHash(t *testing.T) {
	sum := Hash(Text("Nous ne relèverons pas la TVA en 2027."))
	want := "2ff512b6c32124c41dca75800df3b1b22ed9aef4f8253d87030ea32e545b7524"
	if got := hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("textHash = %s, want %s", got, want)
	}
}

func TestBlocksAreSeparated(t *testing.T) {
	root, _ := html.Parse(strings.NewReader("<p>a</p><p>b</p><script>x</script><span>c</span><b>d</b>"))
	if got := Text(plainText(root)); got != "a b cd" {
		t.Fatalf("got %q", got)
	}
}

const page = `<html><body>
<nav>Menu</nav>
<div id="doc">
  <h1 id="tos">Terms</h1><p>One.</p><div class="ad">Buy!</div><p>Two.</p>
  <h1 id="privacy">Privacy</h1><p>Three.</p>
</div>
<footer>Footer</footer>
</body></html>`

func ota(t *testing.T, sel, rm string) string {
	t.Helper()
	decl := `{"name":"Example","terms":{"Terms of Service":{"fetch":"https://e.com/tos","select":` + sel
	if rm != "" {
		decl += `,"remove":` + rm
	}
	decl += `}}}`
	doc, err := ParseOTA([]byte(decl), "Terms of Service")
	if err != nil {
		t.Fatal(err)
	}
	text, err := OTA([]byte(page), doc)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestOTASelectAndRemove(t *testing.T) {
	if got := ota(t, `"#doc"`, `".ad"`); got != "Terms One. Two. Privacy Three." {
		t.Fatalf("got %q", got)
	}
}

func TestOTARanges(t *testing.T) {
	if got := ota(t, `{"startBefore":"#tos","endBefore":"#privacy"}`, `".ad"`); got != "Terms One. Two." {
		t.Fatalf("startBefore/endBefore: got %q", got)
	}
	if got := ota(t, `{"startAfter":"#tos","endAfter":"#doc"}`, `[".ad", {"startBefore":"#privacy","endAfter":"#privacy"}]`); got != "One. Two. Three." {
		t.Fatalf("startAfter/endAfter with range remove: got %q", got)
	}
}

func TestOTARejects(t *testing.T) {
	doc, err := ParseOTA([]byte(`{"name":"E","terms":{"Terms of Service":{"fetch":"https://e.com/tos","select":"#missing"}}}`), "Terms of Service")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OTA([]byte(page), doc); err == nil {
		t.Error("empty selection accepted")
	}
	for _, decl := range []string{
		`{"name":"E","terms":{"Privacy Policy":{"select":"body"}}}`,
		`{"name":"E","terms":{"Terms of Service":{"fetch":"https://e.com/tos","select":"body","executeClientScripts":true}}}`,
		`{"name":"E","terms":{"Terms of Service":{"fetch":"https://e.com/tos","select":"body","filter":["removeAds"]}}}`,
		`{"name":"E","terms":{"Terms of Service":{"combine":[{"fetch":"https://e.com/a","select":"body"}]}}}`,
		`{"name":"E","terms":{"Terms of Service":{"select":"body"}}}`,
		`not json`,
	} {
		if _, err := ParseOTA([]byte(decl), "Terms of Service"); err == nil {
			t.Errorf("ParseOTA(%s) accepted", decl)
		}
	}
}

func TestArticle(t *testing.T) {
	body := `<html><head><title>Rates stay put</title>
<script type="application/ld+json">{"@type":"NewsArticle","isAccessibleForFree":false}</script></head>
<body><nav>Home News Sport</nav><article><h1>Rates stay put</h1>
<p>The central bank kept its main rate unchanged on Tuesday, citing slower inflation across the euro area and weaker growth.</p>
<p>Analysts had expected the decision, which leaves the deposit rate at its current level for a third meeting in a row.</p>
<p>The bank said it would keep watching prices closely and act if needed in the coming months.</p>
</article><footer>Contact</footer></body></html>`
	u, _ := url.Parse("https://news.example/rates")
	text, paywalled, err := Article([]byte(body), u)
	if err != nil {
		t.Fatal(err)
	}
	if !paywalled {
		t.Error("paywall marker missed")
	}
	if !strings.HasPrefix(text, "Rates stay put ") || !strings.Contains(text, "third meeting in a row.") {
		t.Errorf("text = %q", text)
	}
	if strings.Contains(text, "Home News Sport") || strings.Contains(text, "Contact") {
		t.Errorf("navigation kept: %q", text)
	}
}

func TestIsPaywalled(t *testing.T) {
	cases := map[string]bool{
		`{"@type":"NewsArticle","isAccessibleForFree":false}`:                  true,
		`{"isAccessibleForFree": "False"}`:                                     true,
		`{"isAccessibleForFree":true}`:                                         false,
		`<p>no structured data</p>`:                                            false,
		`{"isAccessibleForFree":true,"hasPart":{"isAccessibleForFree":false}}`: true,
	}
	for in, want := range cases {
		if got := isPaywalled([]byte(in)); got != want {
			t.Errorf("isPaywalled(%s) = %v, want %v", in, got, want)
		}
	}
}

func TestRSSItem(t *testing.T) {
	feed := `<?xml version="1.0"?><rss version="2.0"><channel><title>F</title>
<item><title>Other</title><link>https://e.com/other</link><description>No.</description></item>
<item><title>Rates stay put</title><link>https://e.com/rates/?utm=rss</link>
<description><![CDATA[<p>The bank kept rates.</p><p>Second &amp; last.</p>]]></description></item>
</channel></rss>`
	got, err := RSSItem([]byte(feed), "https://e.com/rates")
	if err != nil {
		t.Fatal(err)
	}
	if got != "Rates stay put The bank kept rates. Second & last." {
		t.Fatalf("got %q", got)
	}
	if _, err := RSSItem([]byte(feed), "https://e.com/missing"); err == nil {
		t.Error("missing item accepted")
	}
}

const shortPost = `{"__typename":"Tweet","id_str":"11","text":"Rates &amp; growth: https://t.co/aaaaaaaaaa unchanged https://t.co/mmmmmmmmmm",
"user":{"screen_name":"centralbank"},
"entities":{"urls":[{"url":"https://t.co/aaaaaaaaaa","expanded_url":"https://bank.example/rates","display_url":"bank.example/rates"}]},
"mediaDetails":[{"url":"https://t.co/mmmmmmmmmm"}]}`

const longSynd = `{"__typename":"Tweet","id_str":"22","text":"Upgrade on https://t.co/aaaaaaaaaa tonight. Nodes halt at block 100 and rest https://t.co/mmmmmmmmmm",
"user":{"screen_name":"chain"},"note_tweet":{"id":"x"},
"entities":{"urls":[{"url":"https://t.co/aaaaaaaaaa","expanded_url":"https://chain.example","display_url":"chain.example"}]},
"mediaDetails":[{"url":"https://t.co/mmmmmmmmmm"}]}`

func longFX(id, author, text string) []byte {
	return []byte(`{"code":200,"tweet":{"id":"` + id + `","author":{"screen_name":"` + author + `"},"raw_text":{"text":"` + text + `",
"facets":[{"type":"url","original":"https://t.co/bbbbbbbbbb","replacement":"http://chain.example","display":"chain.example"},
{"type":"media","original":"https://t.co/nnnnnnnnnn","replacement":"https://x.com/chain/status/22/photo/1"}]}}}`)
}

const fullText = "Upgrade on https://t.co/bbbbbbbbbb tonight. Nodes halt at block 100 and restart on v2. https://t.co/nnnnnnnnnn"

func TestXPost(t *testing.T) {
	got, err := XPost([]byte(shortPost))
	if err != nil {
		t.Fatal(err)
	}
	if got != "@centralbank Rates & growth: https://bank.example/rates unchanged" {
		t.Fatalf("got %q", got)
	}
	if _, err := XPost([]byte(longSynd)); !errors.Is(err, ErrLongPost) {
		t.Errorf("long post err = %v, want ErrLongPost", err)
	}
	for _, body := range []string{
		`{"__typename":"TweetTombstone","tombstone":{"text":{"text":"This Post is from an account that no longer exists."}}}`,
		`{"__typename":"Tweet","text":"","user":{"screen_name":"a"}}`,
	} {
		if _, err := XPost([]byte(body)); !errors.Is(err, ErrNotPublicPost) {
			t.Errorf("XPost(%s) err = %v, want ErrNotPublicPost", body, err)
		}
	}
	if _, err := XPost([]byte(`<html>`)); err == nil || errors.Is(err, ErrNotPublicPost) {
		t.Errorf("invalid JSON err = %v", err)
	}
}

func TestXLongPost(t *testing.T) {
	got, err := XLongPost([]byte(longSynd), longFX("22", "Chain", fullText))
	if err != nil {
		t.Fatal(err)
	}
	if got != "@chain Upgrade on http://chain.example tonight. Nodes halt at block 100 and restart on v2." {
		t.Fatalf("got %q", got)
	}
	bad := map[string][]byte{
		"other post":    longFX("23", "chain", fullText),
		"other author":  longFX("22", "mallory", fullText),
		"changed start": longFX("22", "chain", "Upgrade on https://t.co/bbbbbbbbbb tomorrow. Nodes halt at block 100 and restart on v2."),
		"empty text":    longFX("22", "chain", ""),
		"not json":      []byte("<html>"),
	}
	for name, fx := range bad {
		if _, err := XLongPost([]byte(longSynd), fx); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := XLongPost([]byte(shortPost), longFX("11", "centralbank", "Rates")); err == nil {
		t.Error("short post accepted as a long post")
	}
}
