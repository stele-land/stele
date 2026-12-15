package attest

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestReceiptVectors(t *testing.T) {
	seed := sha256.Sum256([]byte("stele test witness 1"))
	key := ed25519.NewKeyFromSeed(seed[:])
	pubkey := [32]byte(key.Public().(ed25519.PublicKey))
	for _, tc := range []struct {
		name              string
		window            int64
		status            uint8
		hash              [32]byte
		digest, signature string
	}{
		{
			name: "available", window: 1796040000, status: 1,
			hash:      sha256.Sum256([]byte("Nous ne relèverons pas la TVA en 2027.")),
			digest:    "a91a6b6fb17464c602e6be75bb50988040fc0038a0830df8a81f0be5ed13fac2",
			signature: "4c944a64958405505fa560f78b03e755a728137e8f60d3820f3eb8960f1144d934ba4809691fde24dc9b0e670637aa0e022aeda15d60b7ba6ab6c0198cd68e0c",
		},
		{
			name: "deleted", window: 1796126400, status: 2,
			digest:    "8e6822e236fad2ffc612af7be187f1823a2a08d440ce874adb1894d312ff810a",
			signature: "81f9dd8f55a4d3765eecf101cf50d206cd347e4f5534f284b085abeba0553d9a65cb033d4d40bea2d8459a6c77ff8d05eeb3d15bbbe7424ce76a39d379ed600d",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			digest, err := Digest("dev", "gno.land/r/stele/stele", 42, tc.window, tc.status, "1", tc.hash)
			if err != nil {
				t.Fatal(err)
			}
			if got := hex.EncodeToString(digest[:]); got != tc.digest {
				t.Fatalf("unexpected digest: %s", got)
			}
			sig := ed25519.Sign(key, digest[:])
			if got := hex.EncodeToString(sig); got != tc.signature {
				t.Fatalf("unexpected signature: %s", got)
			}
			if !Verify(pubkey, digest, [64]byte(sig)) {
				t.Fatal("valid signature rejected")
			}
			sig[0] ^= 1
			if Verify(pubkey, digest, [64]byte(sig)) {
				t.Fatal("altered signature accepted")
			}
		})
	}
}
