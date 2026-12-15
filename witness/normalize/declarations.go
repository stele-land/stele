package normalize

import (
	"embed"
	"encoding/json"
	"io/fs"
	"sort"
	"strings"
)

// The Open Terms Archive declarations witnesses use, pinned like the rest of
// the normalization: changing them changes VERSION.
//
//go:embed declarations/*.json
var declarationFiles embed.FS

var declarations = loadDeclarations()

// OTAFor returns the declaration that applies to pageURL, if any. When several
// documents share a URL, "Terms of Service" wins, then the document type that
// sorts first.
func OTAFor(pageURL string) (OTADoc, bool) {
	d, ok := declarations[declarationKey(pageURL)]
	return d, ok
}

func declarationKey(u string) string {
	return strings.TrimSuffix(u, "/")
}

func loadDeclarations() map[string]OTADoc {
	type entry struct {
		typ string
		doc OTADoc
	}
	byURL := map[string]entry{}
	files, err := fs.Glob(declarationFiles, "declarations/*.json")
	if err != nil {
		panic(err)
	}
	for _, f := range files {
		raw, err := declarationFiles.ReadFile(f)
		if err != nil {
			panic(err)
		}
		types, err := documentTypes(raw)
		if err != nil {
			panic(f + ": " + err.Error())
		}
		for _, typ := range types {
			doc, err := ParseOTA(raw, typ)
			if err != nil {
				continue
			}
			key := declarationKey(doc.Fetch)
			if old, ok := byURL[key]; ok && !preferred(typ, old.typ) {
				continue
			}
			byURL[key] = entry{typ, doc}
		}
	}
	out := make(map[string]OTADoc, len(byURL))
	for k, e := range byURL {
		out[k] = e.doc
	}
	return out
}

func preferred(typ, old string) bool {
	const tos = "Terms of Service"
	if (typ == tos) != (old == tos) {
		return typ == tos
	}
	return typ < old
}

func documentTypes(raw []byte) ([]string, error) {
	var d struct {
		Terms     map[string]any `json:"terms"`
		Documents map[string]any `json:"documents"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, err
	}
	docs := d.Terms
	if docs == nil {
		docs = d.Documents
	}
	types := make([]string, 0, len(docs))
	for t := range docs {
		types = append(types, t)
	}
	sort.Strings(types)
	return types, nil
}
