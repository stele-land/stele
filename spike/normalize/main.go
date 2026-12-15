// Command normalize is the T09 spike: it checks whether independent fetches
// of the same real pages give the same normalized text hash.
//
//	go run . pick                 # freeze the article URLs into sources.lock.csv
//	go run . run -label wifi-1    # fetch every source once, save to out/wifi-1/
//	go run . report               # compare all runs, write report.md
package main

import (
	"compress/gzip"
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Source is one row of sources.csv (and sources.lock.csv, which adds URL).
type Source struct {
	ID, Kind, Name, Ref, URL string
}

const (
	sourcesFile = "sources.csv"
	lockFile    = "sources.lock.csv"
	declDir     = "declarations"
	outDir      = "out"

	postsPerAccount = 2
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "pick":
		err = cmdPick()
	case "run":
		fs := flag.NewFlagSet("run", flag.ExitOnError)
		label := fs.String("label", "", "run name, e.g. wifi-1 or 4g-2 (connection-number)")
		fs.Parse(os.Args[2:])
		err = cmdRun(*label)
	case "report":
		err = cmdReport()
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: normalize pick | run -label <connection-n> | report")
	os.Exit(2)
}

func readCSV(path string) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s is empty", path)
	}
	return rows[1:], nil // drop header
}

func writeCSV(path string, header []string, rows [][]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Write(header)
	w.WriteAll(rows)
	return w.Error()
}

func cmdPick() error {
	rows, err := readCSV(sourcesFile)
	if err != nil {
		return err
	}
	var out [][]string
	skipped := 0
	for _, r := range rows {
		s := Source{ID: r[0], Kind: r[1], Name: r[2], Ref: r[3]}
		switch s.Kind {
		case "ota":
			doc, err := loadOTA(declDir, s.Ref)
			if err != nil {
				return fmt.Errorf("%s: %w", s.ID, err)
			}
			s.URL = doc.Fetch
		case "article":
			s.URL, err = pickArticle(s.Ref)
			if err != nil {
				fmt.Printf("SKIP %s: %v\n", s.ID, err)
				continue
			}
		case "xaccount":
			// Follow the account: freeze its latest original posts.
			urls, via, err := latestPosts(s.Name, postsPerAccount)
			if err != nil {
				fmt.Printf("SKIP %s: no free source answered (%v)\n", s.ID, err)
				skipped++
				continue
			}
			for i, u := range urls {
				id := fmt.Sprintf("%s-%d", s.ID, i+1)
				fmt.Printf("%-22s %s (%s)\n", id, u, via)
				out = append(out, []string{id, "x", s.Name, s.Ref, u})
			}
			continue
		case "x":
			if !tweetID.MatchString(s.Ref) {
				fmt.Printf("SKIP %s: not a post URL\n", s.ID)
				continue
			}
			s.URL = s.Ref
		default:
			return fmt.Errorf("%s: unknown kind %q", s.ID, s.Kind)
		}
		fmt.Printf("%-22s %s\n", s.ID, s.URL)
		out = append(out, []string{s.ID, s.Kind, s.Name, s.Ref, s.URL})
	}
	if err := writeCSV(lockFile, []string{"id", "kind", "name", "ref", "url"}, out); err != nil {
		return err
	}
	fmt.Printf("\n%d sources frozen in %s. Use this same file for every run.\n", len(out), lockFile)
	if skipped > 0 {
		fmt.Printf("%d X accounts were skipped: run `go run . pick` again a bit later.\n", skipped)
	}
	return nil
}

var resultHeader = []string{"id", "kind", "name", "url", "final_url", "status", "raw_sha256", "text_sha256", "text_len", "alt_sha256", "error", "fetched_at", "normalize_version", "paywalled"}

func cmdRun(label string) error {
	if label == "" || strings.ContainsAny(label, "/\\ ") || !strings.Contains(label, "-") {
		return fmt.Errorf("-label is required, as connection-number (e.g. wifi-1, 4g-1)")
	}
	rows, err := readCSV(lockFile)
	if err != nil {
		return fmt.Errorf("%w (run `go run . pick` first)", err)
	}
	dir := filepath.Join(outDir, label)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("%s already exists, pick another label", dir)
	}
	for _, sub := range []string{"text", "raw"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return err
		}
	}
	var out [][]string
	failed := 0
	for i, row := range rows {
		s := Source{ID: row[0], Kind: row[1], Name: row[2], Ref: row[3], URL: row[4]}
		var r Result
		switch s.Kind {
		case "ota":
			r = fetchOTA(s, declDir)
		case "article":
			r = fetchArticle(s)
		case "x":
			r = fetchX(s)
		}
		status := "ok"
		if r.Err != "" {
			status = "FAIL " + r.Err
			failed++
		}
		fmt.Printf("[%2d/%d] %-22s %s\n", i+1, len(rows), s.ID, status)
		if r.Text != "" {
			os.WriteFile(filepath.Join(dir, "text", s.ID+".txt"), []byte(r.Text+"\n"), 0o644)
		}
		if len(r.Raw) > 0 {
			saveGzip(filepath.Join(dir, "raw", s.ID+".gz"), r.Raw)
		}
		out = append(out, []string{r.ID, r.Kind, r.Name, r.URL, r.FinalURL, strconv.Itoa(r.Status),
			r.RawHash, r.TextHash, strconv.Itoa(r.TextLen), r.AltHash, r.Err,
			time.Now().UTC().Format(time.RFC3339), Version, strconv.FormatBool(r.Paywalled)})
		time.Sleep(500 * time.Millisecond) // be polite
	}
	if err := writeCSV(filepath.Join(dir, "results.csv"), resultHeader, out); err != nil {
		return err
	}
	fmt.Printf("\nDone: %d sources, %d failed. Results in %s\n", len(rows), failed, dir)
	return nil
}

func saveGzip(path string, b []byte) {
	f, err := os.Create(path)
	if err != nil {
		return
	}
	defer f.Close()
	zw := gzip.NewWriter(f)
	zw.Write(b)
	zw.Close()
}
