package attest

import (
	"crypto/sha256"
	"encoding/binary"
)

// RegistrationDigest returns the digest to sign with the witness Ed25519 key.
// realmPath is the deployed path and owner is the depositor's Bech32 address.
func RegistrationDigest(chainID, realmPath, owner, operator string, pubkey [32]byte) [32]byte {
	message := []byte("stele/register/v1")
	for _, field := range []string{chainID, realmPath, owner, operator} {
		message = binary.BigEndian.AppendUint32(message, uint32(len(field)))
		message = append(message, field...)
	}
	message = append(message, pubkey[:]...)
	return sha256.Sum256(message)
}
