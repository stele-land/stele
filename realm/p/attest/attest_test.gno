package attest

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestContractVectors(t *testing.T) {
	key, err := hex.DecodeString("17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f8")
	var pubkey [32]byte
	if err != nil || copy(pubkey[:], key) != 32 {
		t.Fatal("invalid public key fixture")
	}
	for _, v := range []struct {
		window            int64
		status            uint8
		hash              [32]byte
		digest, signature string
	}{
		{1796040000, 1, sha256.Sum256([]byte("Nous ne relèverons pas la TVA en 2027.")),
			"a91a6b6fb17464c602e6be75bb50988040fc0038a0830df8a81f0be5ed13fac2",
			"4c944a64958405505fa560f78b03e755a728137e8f60d3820f3eb8960f1144d934ba4809691fde24dc9b0e670637aa0e022aeda15d60b7ba6ab6c0198cd68e0c"},
		{1796126400, 2, [32]byte{},
			"8e6822e236fad2ffc612af7be187f1823a2a08d440ce874adb1894d312ff810a",
			"81f9dd8f55a4d3765eecf101cf50d206cd347e4f5534f284b085abeba0553d9a65cb033d4d40bea2d8459a6c77ff8d05eeb3d15bbbe7424ce76a39d379ed600d"},
	} {
		digest, err := Digest("dev", "gno.land/r/stele/stele", 42, v.window, v.status, "1", v.hash)
		if err != nil || hex.EncodeToString(digest[:]) != v.digest {
			t.Fatalf("digest mismatch for status %d: %v", v.status, err)
		}
		raw, err := hex.DecodeString(v.signature)
		var sig [64]byte
		if err != nil || copy(sig[:], raw) != 64 || !Verify(pubkey, digest, sig) {
			t.Fatal("rejected contract signature")
		}
		digest[0] ^= 1
		if Verify(pubkey, digest, sig) {
			t.Fatal("accepted modified digest")
		}
	}
}

func TestInvalidReceiptFields(t *testing.T) {
	for _, status := range []uint8{0, 2, 3, 4} {
		if _, err := Digest("dev", "realm", 42, 0, status, "1", [32]byte{1}); err == nil {
			t.Fatalf("accepted invalid status/hash combination %d", status)
		}
	}
	if _, err := Digest("dev", "realm", 42, 0, 1, "\xff", [32]byte{}); err == nil {
		t.Fatal("accepted invalid UTF-8")
	}
}

func TestParseSignedVersion(t *testing.T) {
	var b []byte
	b = append(b, 1, 0, 2, 'v', '1')
	for i := 0; i < 32; i++ {
		b = append(b, byte(i))
	}
	for i := 0; i < 64; i++ {
		b = append(b, byte(100+i))
	}
	v, err := ParseSignedVersion(b)
	if err != nil || v.Status != 1 || v.NormVersion != "v1" || v.TextHash[31] != 31 || v.Signature[0] != 100 || v.Signature[63] != 163 {
		t.Fatalf("parsed %+v, %v", v, err)
	}
	for _, bad := range [][]byte{nil, b[:2], b[:len(b)-1], append(append([]byte(nil), b...), 0)} {
		if _, err := ParseSignedVersion(bad); err == nil {
			t.Fatalf("accepted %d bytes", len(bad))
		}
	}
}
