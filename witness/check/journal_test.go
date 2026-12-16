package check

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stele-land/stele/witness/attest"
)

func TestJournalPrunesExpiredWindowsAndRejectsLateReservations(t *testing.T) {
	signer, err := attest.NewSigner(make([]byte, 32), "dev", "gno.land/r/stele/stele")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	open := func() *Journal {
		t.Helper()
		journal, err := OpenJournal(dir, signer)
		if err != nil {
			t.Fatal(err)
		}
		return journal
	}
	journal := open()
	previous, current := int64(900), int64(1200)
	for _, window := range []int64{300, 600, previous, current} {
		receipt := attest.NewReceipt(42, window, 1, "1", "original")
		if err := journal.reserve(signer, receipt, "original"); err != nil {
			t.Fatal(err)
		}
	}
	unrelated := filepath.Join(journal.dir, "keep-300.json")
	if err := os.WriteFile(unrelated, []byte("unrelated"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := journal.Prune(current-600, current-600); err != nil {
		t.Fatal(err)
	}

	restarted := open()
	if err := restarted.Prune(300, 300); err != nil {
		t.Fatal(err)
	}
	for _, window := range []int64{300, 600, previous, current} {
		receipt := attest.NewReceipt(42, window, 1, "1", "changed after restart")
		if err := restarted.reserve(signer, receipt, "changed after restart"); err != nil {
			t.Fatal(err)
		}
		saved, found, err := restarted.load(42, window)
		if err != nil || found != (window >= previous) {
			t.Fatalf("window %d: found=%t, err=%v", window, found, err)
		}
		if found && saved.Text != "original" {
			t.Fatalf("overwrote the reservation for open window %d", window)
		}
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("prune removed an unrelated file: %v", err)
	}
	// A process with a journal opened before pruning must also honor the cutoff.
	old := attest.NewReceipt(42, 600, 1, "1", "changed")
	if err := journal.reserve(signer, old, "changed"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := journal.load(42, 600); err != nil || found {
		t.Fatalf("old journal recreated a pruned reservation: found=%t, err=%v", found, err)
	}
}

func TestJournalKeepsClosedWindowsUntilRemoved(t *testing.T) {
	signer, err := attest.NewSigner(make([]byte, 32), "dev", "gno.land/r/stele/stele")
	if err != nil {
		t.Fatal(err)
	}
	journal, err := OpenJournal(t.TempDir(), signer)
	if err != nil {
		t.Fatal(err)
	}
	for _, window := range []int64{300, 600, 900} {
		if err := journal.reserve(signer, attest.NewReceipt(42, window, 1, "1", "seen"), "seen"); err != nil {
			t.Fatal(err)
		}
	}
	kept := func(want ...bool) {
		t.Helper()
		for i, window := range []int64{300, 600, 900} {
			if _, found, err := journal.load(42, window); err != nil || found != want[i] {
				t.Fatalf("window %d: found=%t, err=%v", window, found, err)
			}
		}
	}
	if err := journal.Prune(600, 0); err != nil {
		t.Fatal(err)
	}
	kept(true, true, true)
	if err := journal.Prune(600, 300); err != nil {
		t.Fatal(err)
	}
	kept(false, true, true)
	// Files of an open window are never removed, so it is never signed twice.
	if err := journal.Prune(600, 900); err != nil {
		t.Fatal(err)
	}
	kept(false, false, true)
}
