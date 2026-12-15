package attest

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

// AttestationSize is the size of one block of SubmitReceipt attestations:
// the witness public key, then its signature.
const AttestationSize = 32 + 64

// MaxOperatorLength is the longest operator name RegisterWitness accepts, in characters.
const MaxOperatorLength = 64

// Receipt is what a witness saw for one capture in one window.
type Receipt struct {
	CaptureID   uint64
	WindowStart int64
	Status      uint8
	NormVersion string
	TextHash    [32]byte
}

// NewReceipt builds the receipt of an observation. text is the normalized
// text. It is hashed only when the content is available (status 1).
func NewReceipt(captureID uint64, windowStart int64, status uint8, normVersion, text string) Receipt {
	r := Receipt{CaptureID: captureID, WindowStart: windowStart, Status: status, NormVersion: normVersion}
	if status == 1 {
		r.TextHash = sha256.Sum256([]byte(text))
	}
	return r
}

// Signer holds a witness key and signs for one realm on one chain.
type Signer struct {
	ChainID   string
	RealmPath string
	key       ed25519.PrivateKey
}

func NewSigner(seed []byte, chainID, realmPath string) (*Signer, error) {
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("witness key seed must be %d bytes, got %d", ed25519.SeedSize, len(seed))
	}
	if chainID == "" || realmPath == "" {
		return nil, errors.New("chain ID and realm path are required")
	}
	return &Signer{ChainID: chainID, RealmPath: realmPath, key: ed25519.NewKeyFromSeed(seed)}, nil
}

// LoadSigner reads a key file written by WriteKeyFile: the hex Ed25519 seed
// on one line. It refuses a file that other users can access.
func LoadSigner(path, chainID, realmPath string) (*Signer, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("key file %s is not a regular file", path)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("key file %s is accessible to other users: run chmod 600 %s", path, path)
	}
	raw, err := io.ReadAll(io.LimitReader(f, 1024))
	if err != nil {
		return nil, err
	}
	seed, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		return nil, fmt.Errorf("key file %s: %w", path, err)
	}
	return NewSigner(seed, chainID, realmPath)
}

// WriteKeyFile creates a key file with a new random seed and returns its
// public key. It never overwrites an existing file.
func WriteKeyFile(path string) ([32]byte, error) {
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		return [32]byte{}, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return [32]byte{}, err
	}
	_, err = f.WriteString(hex.EncodeToString(seed) + "\n")
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
		return [32]byte{}, err
	}
	return [32]byte(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)), nil
}

func (s *Signer) PublicKey() [32]byte {
	return [32]byte(s.key.Public().(ed25519.PublicKey))
}

// Sign returns the attestation block of r for SubmitReceipt.
func (s *Signer) Sign(r Receipt) ([AttestationSize]byte, error) {
	// The realm lists normVersion in space-separated lines, with - for none.
	if r.NormVersion == "" || r.NormVersion == "-" || strings.IndexFunc(r.NormVersion, unicode.IsSpace) >= 0 {
		return [AttestationSize]byte{}, fmt.Errorf("normVersion %q is not allowed", r.NormVersion)
	}
	if r.WindowStart <= 0 {
		return [AttestationSize]byte{}, fmt.Errorf("invalid window start %d", r.WindowStart)
	}
	digest, err := Digest(s.ChainID, s.RealmPath, r.CaptureID, r.WindowStart, r.Status, r.NormVersion, r.TextHash)
	if err != nil {
		return [AttestationSize]byte{}, err
	}
	var block [AttestationSize]byte
	pubkey := s.PublicKey()
	copy(block[:32], pubkey[:])
	copy(block[32:], ed25519.Sign(s.key, digest[:]))
	return block, nil
}

// RegistrationProof signs the proof of possession for RegisterWitness. owner
// is the address of the wallet that deposits the bond.
func (s *Signer) RegistrationProof(owner, operator string) ([64]byte, error) {
	if !utf8.ValidString(operator) || utf8.RuneCountInString(operator) > MaxOperatorLength {
		return [64]byte{}, fmt.Errorf("operator must be valid UTF-8 and at most %d characters", MaxOperatorLength)
	}
	digest := RegistrationDigest(s.ChainID, s.RealmPath, owner, operator, s.PublicKey())
	return [64]byte(ed25519.Sign(s.key, digest[:])), nil
}
