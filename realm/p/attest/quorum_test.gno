package attest

import (
	"encoding/hex"
	"testing"
)

func TestVerifyQuorum(t *testing.T) {
	digest, err := Digest("dev", "gno.land/r/stele/stele", 42, 1796126400, 2, "1", [32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	// Go signatures of the deleted contract vector, with Ed25519 seeds
	// sha256("stele test witness N") for N = 1..5.
	var all []byte
	for _, encoded := range []string{
		"17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f881f9dd8f55a4d3765eecf101cf50d206cd347e4f5534f284b085abeba0553d9a65cb033d4d40bea2d8459a6c77ff8d05eeb3d15bbbe7424ce76a39d379ed600d",
		"c4b5c7985e192f04f709a0f47e1a8b5c65743da6f6ecaf6022c025fd3b911402f59937a71c5392cbbd04a42017cadedc9a1a9dec1f8abf9c8cedcea4548235ba4095ac6977d7ebbaeb576c975ee071033b9c9518057d988bce6a2e7831301d05",
		"cd46e09cae6cd6619038ac218da44048c560b1e37c58f6f353e72a0aec656d09488f3ef1166e9332ebdba78c8af754fbcaa43f948e461783f3b2b1bebce127d7ab3cb5802e6d37c77db264696aa6a273da4dabbb4a44e02313e49b9413c9d407",
		"357724fcfc63b37be7fb4b5c627c85e8f4c5156e91f48e6224cb0ea0e27457cb585f4064391a1b8cc384f3ca4963d0cc244c72cdfcb3098c0e1a8c99083a073f102dac683987090caee26537fe3e1bbb80826c0f469fb1cebe04cbd4322c5a04",
		"c56449010e979eab303a7a8d57aba879834d593bb0b05d81d09b3cfd3d607830c5609fe9bc73dc994a6c7034034c7119e1195ceac062ad748136f52512f47857543dfc3a01997f72a18a6bf4c18a8f3fb38be5c23fc8afe04c82f770c22d7a08",
	} {
		block, err := hex.DecodeString(encoded)
		if err != nil || len(block) != attestationSize {
			t.Fatal("invalid fixture")
		}
		all = append(all, block...)
	}

	active := func(key [32]byte) bool { return true }
	two := all[:2*attestationSize]
	three := all[:3*attestationSize]
	duplicate := append(append([]byte{}, two...), all[:attestationSize]...)
	for _, tc := range []struct {
		name   string
		blocks []byte
		k, n   int
		want   bool
	}{
		{"threshold", three, 3, 5, true},
		{"unanimous", all, 3, 5, true},
		{"smaller committee", two, 2, 3, true},
		{"below threshold", two, 3, 5, false},
		{"raised threshold", three, 4, 5, false},
		{"duplicate key", duplicate, 3, 5, false},
		{"duplicate after quorum", duplicate, 2, 5, false},
		{"too many", all, 3, 4, false},
		{"truncated", all[:len(all)-1], 3, 5, false},
		{"empty", nil, 3, 5, false},
		{"zero threshold", nil, 0, 5, false},
		{"impossible threshold", three, 3, 2, false},
	} {
		if VerifyQuorum(digest, tc.blocks, tc.k, tc.n, active) != tc.want {
			t.Fatal(tc.name)
		}
	}
	all[len(all)-1] ^= 1
	if VerifyQuorum(digest, all, 3, 5, active) {
		t.Fatal("invalid signature after quorum")
	}
	digest[0] ^= 1
	if VerifyQuorum(digest, three, 3, 5, active) {
		t.Fatal("signatures for another digest")
	}
}
