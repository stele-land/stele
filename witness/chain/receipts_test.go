package chain

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func att(b byte) string { return strings.Repeat(fmt.Sprintf("%02x", b), 32) + strings.Repeat("cd", 64) }

func TestParseReceipts(t *testing.T) {
	got, err := ParseReceipts("1796040000 1 1 " + hashA + " 1 " + att(1) + att(2) + att(3) + "\n" +
		"1796043600 2 1 " + zeros + " 0 " + att(1) + att(2) + att(3) + "\n" +
		"1796047200 3 1 " + zeros + " 0 " + att(1) + att(2) + att(3) + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d receipts", len(got))
	}
	if r := got[0]; r.WindowStart != 1796040000 || r.Status != StatusAvailable || r.NormVersion != "1" || r.TextHash[0] != 0xab || !r.TextOnChain || len(r.Attestations) != 3 || r.Attestations[1].PubKey[0] != 2 || r.Attestations[2].Signature[63] != 0xcd {
		t.Errorf("first receipt: %+v", r)
	}
	if r := got[1]; r.Status != StatusDeleted || r.TextHash != [32]byte{} || r.TextOnChain {
		t.Errorf("deletion: %+v", r)
	}
	if r := got[2]; r.Status != StatusAccountUnavailable || r.TextHash != [32]byte{} {
		t.Errorf("account unavailable: %+v", r)
	}
	if got, err := ParseReceipts(""); err != nil || len(got) != 0 {
		t.Errorf("no receipts: %v, %v", got, err)
	}
}

func TestParseReceiptsRejects(t *testing.T) {
	a := att(1) + att(2)
	for _, text := range []string{
		"1796040000 1 1 " + hashA + " 1",
		"x 1 1 " + hashA + " 1 " + a,
		"1796040000 4 1 " + hashA + " 1 " + a,
		"1796040000 1 1 abcd 1 " + a,
		"1796040000 1 1 " + hashA + " 2 " + a,
		"1796040000 1 1 " + zeros + " 0 " + a,
		"1796040000 2 1 " + hashA + " 0 " + a,
		"1796040000 2 1 " + zeros + " 1 " + a,
		"1796040000 3 1 " + hashA + " 0 " + a,
		"1796040000 1 1 " + hashA + " 1 " + a[:100],
		"1796040000 1 1 " + hashA + " 1 ",
		"1796040000 1 1 " + hashA + " 1 " + att(1) + att(1),
		"1796043600 1 1 " + hashA + " 1 " + a + "\n1796040000 1 1 " + hashA + " 1 " + a,
	} {
		if _, err := ParseReceipts(text); err == nil {
			t.Errorf("accepted %.60q", text)
		}
	}
}

func TestReceiptsReadsAllPages(t *testing.T) {
	var lines []string
	for i := 1; i <= PageSize+3; i++ {
		lines = append(lines, fmt.Sprintf("%d 1 1 %s 0 %s", 1796040000+300*i, hashA, att(1)))
	}
	var calls []string
	srv := node(t, func(expr string) (string, string) {
		calls = append(calls, expr)
		var id, after, limit int
		if _, err := fmt.Sscanf(expr, "Receipts(%d, %d, %d)", &id, &after, &limit); err != nil || id != 42 {
			return "", "bad expr " + expr
		}
		start := 0
		if after > 0 {
			start = (after - 1796040000) / 300
		}
		return gnoString(strings.Join(lines[start:min(start+limit, len(lines))], "\n")), ""
	})
	got, err := NewClient(srv.URL).Receipts(context.Background(), realm, 42)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != PageSize+3 || got[PageSize].WindowStart != 1796040000+300*(PageSize+1) {
		t.Fatalf("got %d receipts", len(got))
	}
	want := []string{"Receipts(42, 0, 100)", fmt.Sprintf("Receipts(42, %d, 100)", 1796040000+300*PageSize)}
	if fmt.Sprint(calls) != fmt.Sprint(want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestReceiptText(t *testing.T) {
	srv := node(t, func(expr string) (string, string) {
		if expr == "ReceiptText(42, 1796040000)" {
			return gnoString("Nous ne relèverons pas la TVA en 2027."), ""
		}
		return "", "no text on chain"
	})
	c := NewClient(srv.URL)
	if text, err := c.ReceiptText(context.Background(), realm, 42, 1796040000); err != nil || text != "Nous ne relèverons pas la TVA en 2027." {
		t.Errorf("ReceiptText = %q, %v", text, err)
	}
	if _, err := c.ReceiptText(context.Background(), realm, 42, 1796043600); err == nil {
		t.Error("missing text: want an error")
	}
}
