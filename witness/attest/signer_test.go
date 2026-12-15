package attest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	testChainID = "dev"
	testRealm   = "gno.land/r/stele/stele"
	testOwner   = "g1wdjkuer9wgc47h6lta047h6lta047h6l56jtjc"
)

func testSigner(t *testing.T, n int) *Signer {
	t.Helper()
	seed := sha256.Sum256(fmt.Appendf(nil, "stele test witness %d", n))
	s, err := NewSigner(seed[:], testChainID, testRealm)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSignContractVectors(t *testing.T) {
	s := testSigner(t, 1)
	const pubkey = "17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f8"
	for _, tc := range []struct {
		name      string
		receipt   Receipt
		signature string
	}{
		{"available", NewReceipt(42, 1796040000, 1, "1", "Nous ne relèverons pas la TVA en 2027."),
			"4c944a64958405505fa560f78b03e755a728137e8f60d3820f3eb8960f1144d934ba4809691fde24dc9b0e670637aa0e022aeda15d60b7ba6ab6c0198cd68e0c"},
		{"deleted", NewReceipt(42, 1796126400, 2, "1", "text of a deleted page is not signed"),
			"81f9dd8f55a4d3765eecf101cf50d206cd347e4f5534f284b085abeba0553d9a65cb033d4d40bea2d8459a6c77ff8d05eeb3d15bbbe7424ce76a39d379ed600d"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			block, err := s.Sign(tc.receipt)
			if err != nil {
				t.Fatal(err)
			}
			if got := hex.EncodeToString(block[:]); got != pubkey+tc.signature {
				t.Fatalf("unexpected attestation %s", got)
			}
		})
	}
	r := NewReceipt(42, 1796040000, 1, "1", "Nous ne relèverons pas la TVA en 2027.")
	if got := hex.EncodeToString(r.TextHash[:]); got != "2ff512b6c32124c41dca75800df3b1b22ed9aef4f8253d87030ea32e545b7524" {
		t.Fatalf("unexpected text hash %s", got)
	}
}

func TestSignerRegistrationProof(t *testing.T) {
	proof, err := testSigner(t, 1).RegistrationProof(testOwner, "témoin")
	if err != nil {
		t.Fatal(err)
	}
	want := "5b6a7a92d040d6024b9b55a356cbce77fd51397990d5f67c4b558d2909c7860cc3dd4ca105c716ba724af6e0634e0158ed66a483b737cc4b75ada0a800e64208"
	if got := hex.EncodeToString(proof[:]); got != want {
		t.Fatalf("unexpected proof %s", got)
	}
}

// The realm test registers five witnesses and checks a 3-of-5 quorum with
// these exact bytes: public key, registration proof, deleted receipt signature.
func TestRealmFixturesComeFromSigner(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "realm", "r", "stele", "*_test.gno"))
	if err != nil {
		t.Fatal(err)
	}
	var fixtures [][]string
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		fixtures = append(fixtures, regexp.MustCompile(`"([0-9a-f]{320})"`).FindAllStringSubmatch(string(src), -1)...)
	}
	if len(fixtures) != 5 {
		t.Fatalf("found %d witness fixtures in the realm test, want 5", len(fixtures))
	}
	for i, fixture := range fixtures {
		s := testSigner(t, i+1)
		block, err := s.Sign(NewReceipt(42, 1796126400, 2, "1", ""))
		if err != nil {
			t.Fatal(err)
		}
		proof, err := s.RegistrationProof(testOwner, "témoin")
		if err != nil {
			t.Fatal(err)
		}
		got := hex.EncodeToString(block[:32]) + hex.EncodeToString(proof[:]) + hex.EncodeToString(block[32:])
		if got != fixture[1] {
			t.Fatalf("witness %d: signer output differs from the realm fixture", i+1)
		}
	}
}

func TestSignRejectsInvalidReceipts(t *testing.T) {
	s := testSigner(t, 1)
	for _, r := range []Receipt{
		{CaptureID: 42, WindowStart: 1796040000, Status: 2, NormVersion: "-"},
		{CaptureID: 42, WindowStart: 1796040000, Status: 2, NormVersion: ""},
		{CaptureID: 42, WindowStart: 1796040000, Status: 2, NormVersion: "1 2"},
		{CaptureID: 42, WindowStart: 1796040000, Status: 2, NormVersion: "1\u00a0"},
		{CaptureID: 42, WindowStart: 0, Status: 2, NormVersion: "1"},
		{CaptureID: 42, WindowStart: 1796040000, Status: 4, NormVersion: "1"},
		{CaptureID: 42, WindowStart: 1796040000, Status: 2, NormVersion: "1", TextHash: [32]byte{1}},
	} {
		if _, err := s.Sign(r); err == nil {
			t.Fatalf("signed invalid receipt %+v", r)
		}
	}
	if _, err := NewSigner(make([]byte, 31), testChainID, testRealm); err == nil {
		t.Fatal("accepted a short seed")
	}
	if _, err := NewSigner(make([]byte, 32), "", testRealm); err == nil {
		t.Fatal("accepted an empty chain ID")
	}
}

func TestKeyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "witness.key")
	pubkey, err := WriteKeyFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := LoadSigner(path, testChainID, testRealm)
	if err != nil {
		t.Fatal(err)
	}
	if s.PublicKey() != pubkey {
		t.Fatal("loaded key differs from the written one")
	}
	if _, err := WriteKeyFile(path); err == nil {
		t.Fatal("overwrote an existing key file")
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSigner(path, testChainID, testRealm); err == nil {
		t.Fatal("loaded a key file readable by other users")
	}
	bad := filepath.Join(t.TempDir(), "bad.key")
	if err := os.WriteFile(bad, []byte("not hex\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSigner(bad, testChainID, testRealm); err == nil {
		t.Fatal("loaded a malformed key file")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSigner(dir, testChainID, testRealm); err == nil {
		t.Fatal("loaded a directory as a key file")
	}
}

func TestRegistrationProofRejectsInvalidOperators(t *testing.T) {
	s := testSigner(t, 1)
	for _, operator := range []string{strings.Repeat("é", MaxOperatorLength), ""} {
		if _, err := s.RegistrationProof(testOwner, operator); err != nil {
			t.Fatalf("rejected operator %q: %v", operator, err)
		}
	}
	for _, operator := range []string{strings.Repeat("a", MaxOperatorLength+1), "t\xe9moin"} {
		if _, err := s.RegistrationProof(testOwner, operator); err == nil {
			t.Fatalf("accepted operator %q", operator)
		}
	}
}
