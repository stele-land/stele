package attest

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func fixtureBytes(t *testing.T, value string, dst []byte) {
	b, err := hex.DecodeString(value)
	if err != nil || len(b) != len(dst) {
		t.Fatalf("invalid test fixture %q", value)
	}
	copy(dst, b)
}

func TestContractVector(t *testing.T) {
	const text = "Nous ne relèverons pas la TVA en 2027."
	const cid = "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi"
	textHash := sha256.Sum256([]byte(text))
	rawHash := sha256.Sum256([]byte("<html><body><p>" + text + "</p></body></html>"))
	digest, err := Digest("dev", "gno.land/r/stele/stele", 42, 1796040000, textHash, rawHash, cid)
	if err != nil {
		t.Fatal(err)
	}
	var expected, pubkey [32]byte
	var signature [64]byte
	fixtureBytes(t, "d6f73c605a84e19932561020d9ccc0579c6b113ea7f8e41bb114a58f93e836fd", expected[:])
	fixtureBytes(t, "17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f8", pubkey[:])
	fixtureBytes(t, "70524786cae86508d514da827196b1a2b70658bbdd61ece2911ec1499f8510956cd5c702b4c458b9a5be3cf4b46cb708bc47364891177a5986c6263efd355d0d", signature[:])
	if digest != expected {
		t.Fatalf("unexpected digest %x", digest)
	}
	if !Verify(pubkey, digest, signature) {
		t.Fatal("contract signature rejected")
	}
	digest[0] ^= 1
	if Verify(pubkey, digest, signature) {
		t.Fatal("altered digest accepted")
	}
	signature[0] ^= 1
	if Verify(pubkey, expected, signature) {
		t.Fatal("altered signature accepted")
	}
}

func TestInvalidStrings(t *testing.T) {
	var h [32]byte
	for _, invalid := range []string{strings.Repeat("é", 32768), "\xff"} {
		for _, fields := range [][3]string{{invalid, "", ""}, {"", invalid, ""}, {"", "", invalid}} {
			if _, err := Digest(fields[0], fields[1], 0, 0, h, h, fields[2]); err == nil {
				t.Fatal("invalid string accepted")
			}
		}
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
	var h, expected [32]byte
	fixtureBytes(t, "b37acdacb94e192cc8a4bf6e68682baf21c8be75607c5beb3efa1351bc009386", expected[:])
	digest, err := Digest("ré", "", 0xffffffffffffffff, -2, h, h, "☃")
	if err != nil || digest != expected {
		t.Fatalf("digest %x, error %v", digest, err)
	}
}
