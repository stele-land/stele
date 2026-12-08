package attest

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strings"
	"testing"
)

func TestContractVector(t *testing.T) {
	const (
		chainID = "dev"
		realm   = "gno.land/r/stele/stele"
		text    = "Nous ne relèverons pas la TVA en 2027."
		html    = "<html><body><p>Nous ne relèverons pas la TVA en 2027.</p></body></html>"
		cid     = "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi"
	)
	seed := sha256.Sum256([]byte("stele test witness 1"))
	privateKey := ed25519.NewKeyFromSeed(seed[:])
	pubkey := [32]byte(privateKey.Public().(ed25519.PublicKey))
	textHash := sha256.Sum256([]byte(text))
	rawHash := sha256.Sum256([]byte(html))
	digest, err := Digest(chainID, realm, 42, 1796040000, textHash, rawHash, cid)
	if err != nil {
		t.Fatal(err)
	}
	signature := [64]byte(ed25519.Sign(privateKey, digest[:]))
	for _, value := range []struct {
		name string
		got  []byte
		want string
	}{
		{"pubkey", pubkey[:], "17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f8"},
		{"textHash", textHash[:], "2ff512b6c32124c41dca75800df3b1b22ed9aef4f8253d87030ea32e545b7524"},
		{"rawHash", rawHash[:], "f33f3e86b78a890d2ddbf6aa1b0898ce14c36d0b24cdc5a9b9d3c01e47776e87"},
		{"digest", digest[:], "d6f73c605a84e19932561020d9ccc0579c6b113ea7f8e41bb114a58f93e836fd"},
		{"signature", signature[:], "70524786cae86508d514da827196b1a2b70658bbdd61ece2911ec1499f8510956cd5c702b4c458b9a5be3cf4b46cb708bc47364891177a5986c6263efd355d0d"},
	} {
		if got := hex.EncodeToString(value.got); got != value.want {
			t.Errorf("%s = %s, want %s", value.name, got, value.want)
		}
	}
	if !Verify(pubkey, digest, signature) {
		t.Error("Verify rejected the contract signature")
	}

	alteredSignature := signature
	alteredSignature[0] ^= 1
	if Verify(pubkey, digest, alteredSignature) {
		t.Error("Verify accepted an altered signature")
	}
	alteredDigest := digest
	alteredDigest[0] ^= 1
	if Verify(pubkey, alteredDigest, signature) {
		t.Error("Verify accepted an altered digest")
	}
}

func TestVerifyRejectsSmallOrderKey(t *testing.T) {
	pubkey := [32]byte{1}
	digest := sha256.Sum256([]byte("stele/v1"))
	signature := [64]byte{1}
	if Verify(pubkey, digest, signature) {
		t.Fatal("accepted the identity point as a witness key")
	}
}

func TestSignedWindowAndMultibyteFields(t *testing.T) {
	const expected = "b37acdacb94e192cc8a4bf6e68682baf21c8be75607c5beb3efa1351bc009386"
	var hash [32]byte
	digest, err := Digest("ré", "", math.MaxUint64, -2, hash, hash, "☃")
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(digest[:]); got != expected {
		t.Errorf("digest = %s, want %s", got, expected)
	}
}

func TestDigestValidatesStrings(t *testing.T) {
	longest := strings.Repeat("é", math.MaxUint16/2) + "x"
	for index, field := range []string{"chain ID", "realm path", "CID"} {
		t.Run(field, func(t *testing.T) {
			var hash [32]byte
			values := [3]string{"dev", "gno.land/r/stele/stele", "cid"}
			values[index] = longest
			if _, err := Digest(values[0], values[1], 42, 1796040000, hash, hash, values[2]); err != nil {
				t.Errorf("Digest rejected the maximum byte length: %v", err)
			}
			values[index] = longest + "x"
			if _, err := Digest(values[0], values[1], 42, 1796040000, hash, hash, values[2]); err == nil {
				t.Error("Digest accepted a byte length over 65535")
			}
			values[index] = "\xff"
			if _, err := Digest(values[0], values[1], 42, 1796040000, hash, hash, values[2]); err == nil {
				t.Error("Digest accepted invalid UTF-8")
			}
		})
	}
}
