package attest

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestRegistrationProofVector(t *testing.T) {
	seed := sha256.Sum256([]byte("stele test witness 1"))
	key := ed25519.NewKeyFromSeed(seed[:])
	pubkey := [32]byte(key.Public().(ed25519.PublicKey))
	digest := RegistrationDigest("dev", "gno.land/r/stele/stele", "g1wdjkuer9wgc47h6lta047h6lta047h6l56jtjc", "témoin", pubkey)
	if got := hex.EncodeToString(digest[:]); got != "aea765155b8148dc790f7559094af50212883831ee25a1f6a044fe999c365bd9" {
		t.Fatalf("unexpected registration digest: %s", got)
	}
	proof := ed25519.Sign(key, digest[:])
	if got := hex.EncodeToString(proof); got != "5b6a7a92d040d6024b9b55a356cbce77fd51397990d5f67c4b558d2909c7860cc3dd4ca105c716ba724af6e0634e0158ed66a483b737cc4b75ada0a800e64208" {
		t.Fatalf("unexpected registration proof: %s", got)
	}
}
