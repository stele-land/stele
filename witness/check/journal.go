package check

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/stele-land/stele/witness/attest"
)

// Journal reserves one immutable receipt per signing key, chain, realm,
// capture and window. Reuse its directory whenever the signing key is reused.
type Journal struct {
	dir            string
	mu             sync.Mutex
	prunedThrough  int64
	removedThrough int64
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

// dissentPath marks a window this key already dissented on.
func (j *Journal) dissentPath(captureID uint64, window int64) string {
	return filepath.Join(j.dir, fmt.Sprintf("%d-%d.dissent", captureID, window))
}

func (j *Journal) dissented(captureID uint64, window int64) (bool, error) {
	_, err := os.Stat(j.dissentPath(captureID, window))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// markDissented survives restarts, so a dissent is sent once per window.
func (j *Journal) markDissented(captureID uint64, window int64) error {
	unlock, err := j.lock()
	if err != nil {
		return err
	}
	defer unlock()
	file, err := os.OpenFile(j.dissentPath(captureID, window), os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return syncDirectory(j.dir)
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

// Prune closes windows through cutoff, so no new signature is reserved for
// them, and deletes the files of windows through remove. Signed blocks of
// closed windows stay readable for a dissent until remove passes them. The
// persisted cutoff only advances, even if the system clock goes back.
func (j *Journal) Prune(cutoff, remove int64) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	remove = min(remove, cutoff)
	if cutoff <= j.prunedThrough && remove <= j.removedThrough {
		return nil
	}
	unlock, err := j.lock()
	if err != nil {
		return err
	}
	defer unlock()

	closed, err := j.closedThrough()
	if err != nil {
		return err
	}
	cutoff = max(cutoff, closed)
	if cutoff > closed {
		file, err := j.writeTemp(cutoff)
		if err != nil {
			return err
		}
		defer os.Remove(file)
		if err := os.Rename(file, filepath.Join(j.dir, "closed-through.json")); err != nil {
			return err
		}
	}
	// Always sync before deletion, including when retrying an interrupted prune.
	if err := syncDirectory(j.dir); err != nil {
		return err
	}
	entries, err := os.ReadDir(j.dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		base, known := strings.CutSuffix(entry.Name(), ".json")
		if !known {
			base, known = strings.CutSuffix(entry.Name(), ".dissent")
		}
		capture, window, separated := strings.Cut(base, "-")
		id, idErr := strconv.ParseUint(capture, 10, 64)
		start, startErr := strconv.ParseInt(window, 10, 64)
		if !entry.Type().IsRegular() || !known || !separated || idErr != nil || startErr != nil ||
			(entry.Name() != filepath.Base(j.path(id, start)) && entry.Name() != filepath.Base(j.dissentPath(id, start))) ||
			start <= 0 || start > remove {
			continue
		}
		if err := os.Remove(filepath.Join(j.dir, entry.Name())); err != nil {
			return err
		}
	}
	if err := syncDirectory(j.dir); err != nil {
		return err
	}
	j.prunedThrough = cutoff
	j.removedThrough = max(j.removedThrough, remove)
	return nil
}

func (j *Journal) reserve(signer *attest.Signer, receipt attest.Receipt, text string) error {
	unlock, err := j.lock()
	if err != nil {
		return err
	}
	defer unlock()
	closed, err := j.closedThrough()
	if err != nil {
		return err
	}
	if receipt.WindowStart <= closed {
		return nil
	}
	if _, found, err := j.load(receipt.CaptureID, receipt.WindowStart); found || err != nil {
		return err
	}
	block, err := signer.Sign(receipt)
	if err != nil {
		return err
	}
	file, err := j.writeTemp(signed{Receipt: receipt, Text: text, Block: block})
	if err != nil {
		return err
	}
	defer os.Remove(file)
	// Link publishes the complete file without replacing an earlier reservation.
	if err := os.Link(file, j.path(receipt.CaptureID, receipt.WindowStart)); err != nil {
		return err
	}
	return syncDirectory(j.dir)
}

func (j *Journal) closedThrough() (int64, error) {
	raw, err := os.ReadFile(filepath.Join(j.dir, "closed-through.json"))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	cutoff, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil || cutoff <= 0 {
		return 0, fmt.Errorf("invalid receipt journal cutoff")
	}
	return cutoff, nil
}

func (j *Journal) lock() (func(), error) {
	file, err := os.OpenFile(filepath.Join(j.dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return func() { file.Close() }, nil
}

func (j *Journal) writeTemp(value any) (string, error) {
	file, err := os.CreateTemp(j.dir, ".receipt-*")
	if err != nil {
		return "", err
	}
	err = json.NewEncoder(file).Encode(value)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
