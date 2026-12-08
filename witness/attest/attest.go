// Package attest computes and verifies Stele V1 witness attestations.
package attest

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"unicode/utf8"

	"filippo.io/edwards25519"
	"github.com/stele-land/stele/witness"
)

// Digest computes the SHA-256 digest of the canonical V1 attestation message.
func Digest(chainID, realmPath string, captureID uint64, windowStart int64, textHash, rawHash [32]byte, cid string) ([32]byte, error) {
	for _, field := range []struct{ name, value string }{
		{"chain ID", chainID},
		{"realm path", realmPath},
		{"CID", cid},
	} {
		if len(field.value) > math.MaxUint16 {
			return [32]byte{}, fmt.Errorf("%s exceeds %d bytes", field.name, math.MaxUint16)
		}
		if !utf8.ValidString(field.value) {
			return [32]byte{}, fmt.Errorf("%s is not valid UTF-8", field.name)
		}
	}

	const fixedSize = len(witness.SignedPrefix) + 3*2 + 2*8 + 2*sha256.Size
	message := make([]byte, 0, fixedSize+len(chainID)+len(realmPath)+len(cid))
	message = append(message, witness.SignedPrefix...)
	message = appendString(message, chainID)
	message = appendString(message, realmPath)
	message = binary.BigEndian.AppendUint64(message, captureID)
	message = binary.BigEndian.AppendUint64(message, uint64(windowStart))
	message = append(message, textHash[:]...)
	message = append(message, rawHash[:]...)
	message = appendString(message, cid)
	return sha256.Sum256(message), nil
}

func appendString(message []byte, value string) []byte {
	message = binary.BigEndian.AppendUint16(message, uint16(len(value)))
	return append(message, value...)
}

// Verify reports whether signature is a valid Ed25519 signature of digest.
func Verify(pubkey [32]byte, digest [32]byte, signature [64]byte) bool {
	var point edwards25519.Point
	if _, err := point.SetBytes(pubkey[:]); err != nil {
		return false
	}
	// Match Gno's rejection of small-order witness keys. Multiplication by
	// the cofactor maps each small-order point to the identity.
	if point.MultByCofactor(&point).Equal(edwards25519.NewIdentityPoint()) == 1 {
		return false
	}
	return ed25519.Verify(pubkey[:], digest[:], signature[:])
}
