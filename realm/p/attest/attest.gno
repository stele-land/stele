// Package attest verifies witness signatures over Stele capture attestations.
package attest

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"unicode/utf8"
)

// Version is the signed-message prefix defined in docs/CONTRACT.md.
const Version = "stele/v1"

// Digest hashes the canonical witness message for a capture.
func Digest(chainID, realmPath string, captureID uint64, windowStart int64, textHash, rawHash [32]byte, cid string) ([32]byte, error) {
	for _, s := range []string{chainID, realmPath, cid} {
		if len(s) > 65535 {
			return [32]byte{}, errors.New("attestation string exceeds 65535 bytes")
		}
		if !utf8.ValidString(s) {
			return [32]byte{}, errors.New("attestation string is not valid UTF-8")
		}
	}

	message := make([]byte, 0, len(Version)+3*2+2*8+len(textHash)+len(rawHash)+len(chainID)+len(realmPath)+len(cid))
	message = append(message, []byte(Version)...)
	message = appendString(message, chainID)
	message = appendString(message, realmPath)
	var numbers [16]byte
	binary.BigEndian.PutUint64(numbers[:8], captureID)
	binary.BigEndian.PutUint64(numbers[8:], uint64(windowStart))
	message = append(message, numbers[:]...)
	message = append(message, textHash[:]...)
	message = append(message, rawHash[:]...)
	message = appendString(message, cid)
	return sha256.Sum256(message), nil
}

func appendString(message []byte, s string) []byte {
	var length [2]byte
	binary.BigEndian.PutUint16(length[:], uint16(len(s)))
	message = append(message, length[:]...)
	return append(message, []byte(s)...)
}

// Verify reports whether signature authenticates the digest under pubkey.
func Verify(pubkey [32]byte, digest [32]byte, signature [64]byte) bool {
	return ed25519.Verify(pubkey[:], digest[:], signature[:])
}
