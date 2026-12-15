package normalize

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
)

// Open Terms Archive declarations: https://docs.opentermsarchive.org/terms/reference/declaration/
// Supported: fetch, select and remove, with CSS selectors and ranges.
// Declarations that need executeClientScripts, filters or combine (a text
// assembled from several pages) are rejected.

type OTADoc struct {
	Fetch                string          `json:"fetch"`
	Select               json.RawMessage `json:"select"`
	Remove               json.RawMessage `json:"remove"`
	ExecuteClientScripts bool            `json:"executeClientScripts"`
	Filter               json.RawMessage `json:"filter"`
	Combine              json.RawMessage `json:"combine"`
}

type otaDeclaration struct {
	Name      string            `json:"name"`
	Terms     map[string]OTADoc `json:"terms"`
	Documents map[string]OTADoc `json:"documents"`
}

type otaRange struct {
	StartBefore string `json:"startBefore"`
	StartAfter  string `json:"startAfter"`
	EndBefore   string `json:"endBefore"`
	EndAfter    string `json:"endAfter"`
}

type otaSel struct {
	CSS   string
	Range *otaRange
}

// ParseOTA reads one document type, such as "Terms of Service", from an Open
// Terms Archive declaration file.
func ParseOTA(raw []byte, typ string) (OTADoc, error) {
	var d otaDeclaration
	if err := json.Unmarshal(raw, &d); err != nil {
		return OTADoc{}, fmt.Errorf("ota declaration: %w", err)
	}
	docs := d.Terms
	if docs == nil {
		docs = d.Documents
	}
	doc, ok := docs[typ]
	if !ok {
		return OTADoc{}, fmt.Errorf("ota declaration %q: no %q document", d.Name, typ)
	}
	if doc.ExecuteClientScripts || len(doc.Filter) > 0 || len(doc.Combine) > 0 {
		return OTADoc{}, fmt.Errorf("ota declaration %q: needs scripts, filters or combine, not supported", d.Name)
	}
	if doc.Fetch == "" {
		return OTADoc{}, fmt.Errorf("ota declaration %q: %q has no fetch URL", d.Name, typ)
	}
	return doc, nil
}

// parseSels accepts a string, a range object, or an array of both.
func parseSels(raw json.RawMessage) ([]otaSel, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var items []json.RawMessage
	if raw[0] == '[' {
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, err
		}
	} else {
		items = []json.RawMessage{raw}
	}
	var out []otaSel
	for _, it := range items {
		var s string
		if json.Unmarshal(it, &s) == nil {
			out = append(out, otaSel{CSS: s})
			continue
		}
		var r otaRange
		if err := json.Unmarshal(it, &r); err != nil {
			return nil, err
		}
		out = append(out, otaSel{Range: &r})
	}
	return out, nil
}

func first(root *html.Node, css string) (*html.Node, error) {
	sel, err := cascadia.Compile(css)
	if err != nil {
		return nil, fmt.Errorf("selector %q: %w", css, err)
	}
	n := sel.MatchFirst(root)
	if n == nil {
		return nil, fmt.Errorf("selector %q matched nothing", css)
	}
	return n, nil
}

func all(root *html.Node, css string) ([]*html.Node, error) {
	sel, err := cascadia.Compile(css)
	if err != nil {
		return nil, fmt.Errorf("selector %q: %w", css, err)
	}
	return sel.MatchAll(root), nil
}

// rangeText returns the text nodes that lie inside a range, in the same
// sense as the DOM Range used by Open Terms Archive.
func rangeText(root *html.Node, r *otaRange) (map[*html.Node]bool, error) {
	pick := func(a, b string) (string, bool) {
		if a != "" {
			return a, true
		}
		return b, false
	}
	startCSS, startBefore := pick(r.StartBefore, r.StartAfter)
	endCSS, endBefore := pick(r.EndBefore, r.EndAfter)
	if startCSS == "" || endCSS == "" {
		return nil, errors.New("range needs a start and an end")
	}
	start, err := first(root, startCSS)
	if err != nil {
		return nil, err
	}
	end, err := first(root, endCSS)
	if err != nil {
		return nil, err
	}
	in := map[*html.Node]bool{}
	inside, started, reversed := false, false, false
	open := func() {
		inside, started = true, true
	}
	shut := func() {
		if !started {
			reversed = true
		}
		inside = false
	}
	walk(root,
		func(n *html.Node) {
			if n == start && startBefore {
				open()
			}
			if n == end && endBefore {
				shut()
			}
		},
		func(n *html.Node) {
			if n == start && !startBefore {
				open()
			}
			if n == end && !endBefore {
				shut()
			}
		},
		func(n *html.Node) {
			if inside {
				in[n] = true
			}
		})
	if reversed {
		return nil, fmt.Errorf("range end %q comes before its start %q", endCSS, startCSS)
	}
	return in, nil
}

// OTA returns the normalized text of a page fetched from doc.Fetch.
func OTA(body []byte, doc OTADoc) (string, error) {
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	text, err := extractOTA(root, doc)
	if err != nil {
		return "", err
	}
	return Text(text), nil
}

// extractOTA applies remove, then select, and returns the selected text.
func extractOTA(root *html.Node, doc OTADoc) (string, error) {
	removes, err := parseSels(doc.Remove)
	if err != nil {
		return "", err
	}
	for _, s := range removes {
		if s.Range != nil {
			in, err := rangeText(root, s.Range)
			if err != nil {
				return "", fmt.Errorf("remove: %w", err)
			}
			for n := range in {
				n.Data = ""
			}
			continue
		}
		nodes, err := all(root, s.CSS)
		if err != nil {
			return "", err
		}
		for _, n := range nodes {
			if n.Parent != nil {
				n.Parent.RemoveChild(n)
			}
		}
	}

	selects, err := parseSels(doc.Select)
	if err != nil {
		return "", err
	}
	if len(selects) == 0 {
		selects = []otaSel{{CSS: "body"}}
	}
	roots := map[*html.Node]bool{}
	texts := map[*html.Node]bool{}
	for _, s := range selects {
		if s.Range != nil {
			in, err := rangeText(root, s.Range)
			if err != nil {
				return "", fmt.Errorf("select: %w", err)
			}
			for n := range in {
				texts[n] = true
			}
			continue
		}
		nodes, err := all(root, s.CSS)
		if err != nil {
			return "", err
		}
		for _, n := range nodes {
			roots[n] = true
		}
	}

	depth := 0 // number of selected ancestors currently open
	text := collectText(root,
		func(n *html.Node) bool { return depth > 0 || texts[n] },
		func(n *html.Node) {
			if roots[n] {
				depth++
			}
		},
		func(n *html.Node) {
			if roots[n] {
				depth--
			}
		})
	if Text(text) == "" {
		return "", errors.New("selection is empty")
	}
	return text, nil
}
