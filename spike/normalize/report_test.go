package main

import (
	"strings"
	"testing"
)

func resultRow(id, url, textHash string) []string {
	row := make([]string, len(resultHeader))
	row[0], row[1], row[colURL], row[colText], row[colNorm] = id, "x", url, textHash, Version
	return row
}

func testRun(label string, rows ...[]string) run {
	r := run{label: label, version: Version, rows: map[string][]string{}}
	for _, row := range rows {
		r.rows[row[0]] = row
	}
	return r
}

func TestReusedIDIsNotCountedForQuorum(t *testing.T) {
	const locked, other = "https://x.com/BFMTV/status/1", "https://x.com/BFMTV/status/2"
	lock := [][]string{{"x-bfmtv-2", "x", "BFMTV", "", locked}}
	runs := []run{
		testRun("a-1", resultRow("x-bfmtv-2", locked, "A")),
		testRun("b-1", resultRow("x-bfmtv-2", other, "B")),
		testRun("c-1", resultRow("x-bfmtv-2", other, "B")),
	}
	s := computeStats(lock, runs, 2)[0]
	if s.pattern != "Axx" || !s.mismatch || s.ok != 1 || s.quorum || s.strict {
		t.Fatalf("stat = %+v, want pattern Axx, mismatch, no quorum", s)
	}
	if len(s.errs) != 2 || !strings.Contains(s.errs[0], other) {
		t.Errorf("errs = %q", s.errs)
	}
}

func TestSameVersion(t *testing.T) {
	old := testRun("old-1")
	old.version = "spike-old"
	kept, aside := sameVersion([]run{testRun("a-1"), old, testRun("b-1")}, Version)
	if len(kept) != 2 || len(aside) != 1 || aside[0].label != "old-1" {
		t.Fatalf("kept %d, aside %v", len(kept), aside)
	}
}
