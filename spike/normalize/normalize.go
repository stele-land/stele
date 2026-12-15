package main

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/text/unicode/norm"
)

// Version of the normalization rules tested by this spike.
const Version = "spike-0"

// NormalizeText applies the contract rules: UTF-8 NFC, every run of
// whitespace collapsed to a single space, leading and trailing spaces removed.
func NormalizeText(s string) string {
	s = norm.NFC.String(s)
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) || r == '\u200b' || r == '\ufeff' {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

// Hash returns the hex sha256 of s.
func Hash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// skipped elements never contribute text.
var skipped = map[string]bool{
	"script": true, "style": true, "noscript": true, "template": true,
	"head": true, "svg": true, "iframe": true,
}

// blocks get a separator around them so that "<p>a</p><p>b</p>" gives "a b".
var blocks = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true,
	"br": true, "dd": true, "details": true, "div": true, "dl": true, "dt": true,
	"figcaption": true, "figure": true, "footer": true, "form": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"header": true, "hr": true, "li": true, "main": true, "nav": true,
	"ol": true, "p": true, "pre": true, "section": true, "summary": true,
	"table": true, "td": true, "th": true, "tr": true, "ul": true,
}

// walk visits the tree in document order. enter and exit are called for
// element nodes, text for text nodes. Skipped elements are not visited.
func walk(n *html.Node, enter, exit func(*html.Node), text func(*html.Node)) {
	switch n.Type {
	case html.TextNode:
		text(n)
		return
	case html.ElementNode:
		if skipped[n.Data] {
			return
		}
		enter(n)
		defer exit(n)
	case html.CommentNode, html.DoctypeNode:
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, enter, exit, text)
	}
}

// collectText returns the text of the nodes accepted by keep, in document
// order, with a newline at every block boundary.
func collectText(root *html.Node, keep func(*html.Node) bool, enter, exit func(*html.Node)) string {
	var b strings.Builder
	sep := func(n *html.Node) {
		if blocks[n.Data] {
			b.WriteByte('\n')
		}
	}
	walk(root,
		func(n *html.Node) { enter(n); sep(n) },
		func(n *html.Node) { exit(n); sep(n) },
		func(n *html.Node) {
			if keep(n) {
				b.WriteString(n.Data)
			}
		})
	return b.String()
}

// plainText returns the visible text of a whole subtree.
func plainText(root *html.Node) string {
	nop := func(*html.Node) {}
	return collectText(root, func(*html.Node) bool { return true }, nop, nop)
}
