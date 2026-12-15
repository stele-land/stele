package check

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/stele-land/stele/witness/attest"
)

// Journal reserves one immutable receipt per signing key, chain, realm,
// capture and window. Reuse its directory whenever the signing key is reused.
type Journal struct {
	dir string
}

func OpenJournal(dir string, signer *attest.Signer) (*Journal, error) {
	domain, err := attest.Digest(signer.ChainID, signer.RealmPath, 0, 0, 1, "", [32]byte{})
	if err != nil {
		return nil, err
	}
	key := signer.PublicKey()
	namespace := sha256.Sum256(append(domain[:], key[:]...))
	dir = filepath.Join(dir, hex.EncodeToString(namespace[:]))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	// Persist the journal directory entries before any signatures can leave it.
	for path := filepath.Dir(dir); ; path = filepath.Dir(path) {
		if err := syncDirectory(path); err != nil {
			return nil, err
		}
		if parent := filepath.Dir(path); parent == path || path == "." {
			break
		}
	}
	return &Journal{dir: dir}, nil
}

func (j *Journal) path(captureID uint64, window int64) string {
	return filepath.Join(j.dir, fmt.Sprintf("%d-%d.json", captureID, window))
}

func (j *Journal) load(captureID uint64, window int64) (signed, bool, error) {
	raw, err := os.ReadFile(j.path(captureID, window))
	if errors.Is(err, os.ErrNotExist) {
		return signed{}, false, nil
	}
	if err != nil {
		return signed{}, false, err
	}
	var candidate signed
	if err := json.Unmarshal(raw, &candidate); err != nil {
		return signed{}, false, err
	}
	if candidate.Receipt.CaptureID != captureID || candidate.Receipt.WindowStart != window {
		return signed{}, false, fmt.Errorf("journal entry does not match capture %d window %d", captureID, window)
	}
	return candidate, true, nil
}

func (j *Journal) reserve(candidate signed) (signed, error) {
	receipt := candidate.Receipt
	file, err := os.CreateTemp(j.dir, ".receipt-*")
	if err != nil {
		return signed{}, err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(candidate)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return signed{}, err
	}
	// Link publishes the complete file without replacing an earlier reservation.
	err = os.Link(file.Name(), j.path(receipt.CaptureID, receipt.WindowStart))
	if err != nil && !errors.Is(err, os.ErrExist) {
		return signed{}, err
	}
	if err := syncDirectory(j.dir); err != nil {
		return signed{}, err
	}
	reserved, found, err := j.load(receipt.CaptureID, receipt.WindowStart)
	if err == nil && !found {
		err = errors.New("receipt reservation disappeared")
	}
	return reserved, err
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
