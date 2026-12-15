package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type run struct {
	label, conn string
	version     string              // normalize_version of its rows
	rows        map[string][]string // id -> result row
}

type stat struct {
	id, kind, name string
	pattern        string // one letter per run, "-" for a failure
	ok, runs       int
	distinct       int
	biggest        int
	strict, quorum bool
	rawSame        bool
	altSame        bool
	altRuns        int
	paywalled      bool
	errs           []string
	mismatch       bool // a run fetched another URL under this id
	variants       []variant
}

type variant struct {
	hash  string
	count int
	label string // one run that produced it
}

const (
	colURL  = 3
	colNorm = 12
	lockURL = 4
	colText = 7
	colRaw  = 6
	colAlt  = 9
	colErr  = 10
	colPay  = 13
)

func loadRuns() ([]run, error) {
	dirs, err := filepath.Glob(filepath.Join(outDir, "*", "results.csv"))
	if err != nil {
		return nil, err
	}
	sort.Strings(dirs)
	var runs []run
	for _, p := range dirs {
		rows, err := readCSV(p)
		if err != nil {
			return nil, err
		}
		label := filepath.Base(filepath.Dir(p))
		conn := label
		if i := strings.LastIndex(label, "-"); i > 0 {
			conn = label[:i]
		}
		r := run{label: label, conn: conn, rows: map[string][]string{}}
		for _, row := range rows {
			r.rows[row[0]] = row
			v := ""
			if len(row) > colNorm {
				v = row[colNorm]
			}
			if len(r.rows) == 1 {
				r.version = v
			} else if v != r.version {
				return nil, fmt.Errorf("%s: mixes normalization versions %q and %q", p, r.version, v)
			}
		}
		runs = append(runs, r)
	}
	return runs, nil
}

// sameVersion keeps the runs made with normalization version v: texts from
// different versions are not comparable. It also returns the runs set aside.
func sameVersion(runs []run, v string) (kept, aside []run) {
	for _, r := range runs {
		if r.version == v {
			kept = append(kept, r)
		} else {
			aside = append(aside, r)
		}
	}
	return kept, aside
}

func cmdReport() error {
	all, err := loadRuns()
	if err != nil {
		return err
	}
	runs, aside := sameVersion(all, Version)
	if len(runs) < 2 {
		return fmt.Errorf("need at least 2 runs with normalization version %s in %s/, found %d", Version, outDir, len(runs))
	}
	lock, err := readCSV(lockFile)
	if err != nil {
		return err
	}
	quorumMin := int(math.Ceil(0.6 * float64(len(runs)))) // 3 of 5 -> 60%
	stats := computeStats(lock, runs, quorumMin)
	return writeReport(stats, runs, aside, quorumMin)
}

// computeStats compares the runs page by page. A row whose URL is not the
// locked URL of its id is another page (pick may reuse an id): it is marked
// "x" and left out before the quorum is computed.
func computeStats(lock [][]string, runs []run, quorumMin int) []stat {
	var stats []stat
	for _, src := range lock {
		s := stat{id: src[0], kind: src[1], name: src[2], runs: len(runs)}
		letters := map[string]byte{}
		counts := map[string]int{}
		raws := map[string]bool{}
		alts := map[string]bool{}
		var pat strings.Builder
		for _, r := range runs {
			row, ok := r.rows[s.id]
			if ok && row[colURL] != src[lockURL] {
				pat.WriteByte('x')
				s.mismatch = true
				s.errs = append(s.errs, fmt.Sprintf("%s: fetched %s, not the locked %s", r.label, row[colURL], src[lockURL]))
				continue
			}
			if !ok || row[colText] == "" {
				pat.WriteByte('-')
				if ok && row[colErr] != "" {
					s.errs = append(s.errs, r.label+": "+row[colErr])
				}
				continue
			}
			if len(row) > colPay && row[colPay] == "true" {
				s.paywalled = true
			}
			h := row[colText]
			if _, seen := letters[h]; !seen {
				letters[h] = byte('A' + len(letters))
				s.variants = append(s.variants, variant{hash: h, label: r.label})
			}
			pat.WriteByte(letters[h])
			counts[h]++
			raws[row[colRaw]] = true
			if row[colAlt] != "" {
				alts[row[colAlt]] = true
				s.altRuns++
			}
			s.ok++
		}
		s.pattern = pat.String()
		s.distinct = len(counts)
		for i := range s.variants {
			s.variants[i].count = counts[s.variants[i].hash]
			if s.variants[i].count > s.biggest {
				s.biggest = s.variants[i].count
			}
		}
		sort.SliceStable(s.variants, func(i, j int) bool { return s.variants[i].count > s.variants[j].count })
		s.strict = s.ok == s.runs && s.distinct == 1
		s.quorum = s.biggest >= quorumMin
		s.rawSame = s.ok == s.runs && len(raws) == 1
		s.altSame = s.altRuns == s.runs && len(alts) == 1
		stats = append(stats, s)
	}
	return stats
}

func writeReport(stats []stat, runs, aside []run, quorumMin int) error {
	var b strings.Builder
	labels := make([]string, len(runs))
	for i, r := range runs {
		labels[i] = r.label
	}
	fmt.Fprintf(&b, "# T09 · Normalization spike report\n\n")
	fmt.Fprintf(&b, "Normalization version: `%s`. Runs (in pattern order): %s.\n\n", Version, "`"+strings.Join(labels, "`, `")+"`")
	if len(aside) > 0 {
		var notes []string
		for _, r := range aside {
			notes = append(notes, fmt.Sprintf("`%s` (version `%s`)", r.label, r.version))
		}
		fmt.Fprintf(&b, "Set aside, made with another normalization version: %s.\n\n", strings.Join(notes, ", "))
	}
	fmt.Fprintf(&b, "- **Same text**: every run succeeded and gave the same text hash (the G1 metric).\n")
	fmt.Fprintf(&b, "- **Quorum**: at least %d of %d runs share one text hash (like 3 of 5 witnesses).\n", quorumMin, len(runs))
	fmt.Fprintf(&b, "- **Same raw**: the raw response bytes were identical in every run. Contract v1 signs rawHash and cid, so its quorum needs this too.\n")
	fmt.Fprintf(&b, "- **Same alt**: the second path (RSS item for articles, oEmbed for X) gave the same hash in every run.\n\n")

	fmt.Fprintf(&b, "## Summary\n\n| Kind | Pages | Same text | Quorum | Same raw | Same alt |\n|---|---|---|---|---|---|\n")
	kinds := []string{"ota", "article", "x"}
	var all [5]int
	for _, k := range kinds {
		var c [5]int
		for _, s := range stats {
			if s.kind != k {
				continue
			}
			c[0]++
			c[1] += b2i(s.strict)
			c[2] += b2i(s.quorum)
			c[3] += b2i(s.rawSame)
			c[4] += b2i(s.altSame)
		}
		for i := range c {
			all[i] += c[i]
		}
		alt := pct(c[4], c[0])
		if k == "ota" {
			alt = "n/a"
		}
		fmt.Fprintf(&b, "| %s | %d | %s | %s | %s | %s |\n", k, c[0], pct(c[1], c[0]), pct(c[2], c[0]), pct(c[3], c[0]), alt)
	}
	fmt.Fprintf(&b, "| **all** | %d | **%s** | %s | %s | |\n\n", all[0], pct(all[1], all[0]), pct(all[2], all[0]), pct(all[3], all[0]))

	rate := 100 * float64(all[1]) / float64(max(all[0], 1))
	verdict := "✅ ≥ 80 %: keep the full normalized text."
	switch {
	case rate < 50:
		verdict = "❌ < 50 %: certify the short extracted text instead of the whole page."
	case rate < 80:
		verdict = "⚠️ 50–80 %: keep only the source kinds that pass, show \"divergence\" for the others."
	}
	fmt.Fprintf(&b, "**Gate G1 (raw reading, to confirm in T10):** %s\n\n", verdict)

	fmt.Fprintf(&b, "## Per page\n\nPattern: one letter per run, same letter = same text hash, `-` = failed, `x` = the run fetched another URL under this id.\n\n")
	fmt.Fprintf(&b, "| Page | Kind | Pattern | Same text | Quorum | Same raw | Same alt |\n|---|---|---|---|---|---|---|\n")
	for _, s := range stats {
		alt := yes(s.altSame)
		if s.kind == "ota" {
			alt = "n/a"
		}
		fmt.Fprintf(&b, "| %s | %s | `%s` | %s | %s | %s | %s |\n", s.id, s.kind, s.pattern, yes(s.strict), yes(s.quorum), yes(s.rawSame), alt)
	}

	var paid []string
	for _, s := range stats {
		if s.paywalled {
			paid = append(paid, s.id)
		}
	}
	fmt.Fprintf(&b, "\n## Paywalled articles\n\n")
	if len(paid) == 0 {
		fmt.Fprintf(&b, "None detected.\n")
	} else {
		fmt.Fprintf(&b, "%d page(s) declare `isAccessibleForFree: false`: only the public part was certified (%s).\n", len(paid), strings.Join(paid, ", "))
	}

	fmt.Fprintf(&b, "\n## Divergences\n\nFirst difference between the two most common versions.\n\n")
	for _, s := range stats {
		if s.strict {
			continue
		}
		fmt.Fprintf(&b, "### %s (%s)\n\n", s.id, s.name)
		for _, e := range s.errs {
			fmt.Fprintf(&b, "- error %s\n", e)
		}
		if len(s.variants) >= 2 {
			a := readText(s.variants[0].label, s.id)
			c := readText(s.variants[1].label, s.id)
			x, y := firstDiff(a, c)
			fmt.Fprintf(&b, "- A (%d runs, %d chars): `…%s…`\n- B (%d runs, %d chars): `…%s…`\n",
				s.variants[0].count, len(a), x, s.variants[1].count, len(c), y)
		}
		b.WriteString("\n")
	}

	if err := os.WriteFile("report.md", []byte(b.String()), 0o644); err != nil {
		return err
	}
	fmt.Printf("Same text: %s of %d pages. %s\nFull report in report.md\n", pct(all[1], all[0]), all[0], verdict)
	return nil
}

func readText(label, id string) string {
	b, _ := os.ReadFile(filepath.Join(outDir, label, "text", id+".txt"))
	return strings.TrimSpace(string(b))
}

// firstDiff returns about 60 characters around the first difference.
func firstDiff(a, b string) (string, string) {
	ra, rb := []rune(a), []rune(b)
	i := 0
	for i < len(ra) && i < len(rb) && ra[i] == rb[i] {
		i++
	}
	cut := func(r []rune) string {
		lo, hi := max(i-30, 0), min(i+30, len(r))
		return strings.ReplaceAll(string(r[lo:hi]), "`", "'")
	}
	return cut(ra), cut(rb)
}

func b2i(v bool) int {
	if v {
		return 1
	}
	return 0
}

func yes(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}

func pct(n, d int) string {
	if d == 0 {
		return "n/a"
	}
	return fmt.Sprintf("%d/%d (%d %%)", n, d, int(math.Round(100*float64(n)/float64(d))))
}
