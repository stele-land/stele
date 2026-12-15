package main

import (
	"encoding/json"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestNormalizeText(t *testing.T) {
	cases := map[string]string{
		"  a\n\n b\t c  ": "a b c",
		"e\u0301":         "é", // NFD -> NFC
		"a\u00a0b\u200bc": "a b c",
		"":                "",
		"\n \t":           "",
	}
	for in, want := range cases {
		if got := NormalizeText(in); got != want {
			t.Errorf("NormalizeText(%q) = %q, want %q", in, got, want)
		}
	}
}

// The contract test vector: textHash of the example sentence.
func TestContractTextHash(t *testing.T) {
	got := Hash([]byte(NormalizeText("Nous ne relèverons pas la TVA en 2027.")))
	want := "2ff512b6c32124c41dca75800df3b1b22ed9aef4f8253d87030ea32e545b7524"
	if got != want {
		t.Fatalf("textHash = %s, want %s", got, want)
	}
}

func TestBlocksAreSeparated(t *testing.T) {
	root, _ := html.Parse(strings.NewReader("<p>a</p><p>b</p><script>x</script><span>c</span><b>d</b>"))
	if got := NormalizeText(plainText(root)); got != "a b cd" {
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

func extract(t *testing.T, sel, rm string) string {
	t.Helper()
	root, _ := html.Parse(strings.NewReader(page))
	doc := otaDoc{Select: json.RawMessage(sel)}
	if rm != "" {
		doc.Remove = json.RawMessage(rm)
	}
	text, err := ExtractOTA(root, doc)
	if err != nil {
		t.Fatal(err)
	}
	return NormalizeText(text)
}

func TestOTASelectAndRemove(t *testing.T) {
	if got := extract(t, `"#doc"`, `".ad"`); got != "Terms One. Two. Privacy Three." {
		t.Fatalf("got %q", got)
	}
}

func TestOTARanges(t *testing.T) {
	if got := extract(t, `{"startBefore":"#tos","endBefore":"#privacy"}`, `".ad"`); got != "Terms One. Two." {
		t.Fatalf("startBefore/endBefore: got %q", got)
	}
	if got := extract(t, `{"startAfter":"#tos","endAfter":"#doc"}`, `[".ad", {"startBefore":"#privacy","endAfter":"#privacy"}]`); got != "One. Two. Three." {
		t.Fatalf("startAfter/endAfter with range remove: got %q", got)
	}
}

func TestOTAEmptySelection(t *testing.T) {
	root, _ := html.Parse(strings.NewReader(page))
	if _, err := ExtractOTA(root, otaDoc{Select: json.RawMessage(`"#missing"`)}); err == nil {
		t.Fatal("expected an error for an empty selection")
	}
}

func TestDeclarationsLoad(t *testing.T) {
	rows, err := readCSV(sourcesFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r[1] != "ota" {
			continue
		}
		doc, err := loadOTA(declDir, r[3])
		if err != nil {
			t.Errorf("%s: %v", r[0], err)
			continue
		}
		if _, err := parseSels(doc.Select); err != nil {
			t.Errorf("%s select: %v", r[0], err)
		}
		if _, err := parseSels(doc.Remove); err != nil {
			t.Errorf("%s remove: %v", r[0], err)
		}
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
