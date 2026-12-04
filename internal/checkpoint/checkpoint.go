// Package checkpoint persists per-action checkpoints so repeated runs of the
// same conversion can detect stale state. A checkpoint recorded by an older
// converter version conflicts with the current version and must be verified
// before the action proceeds.
package checkpoint

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Version identifies the converter behavior a checkpoint was recorded with.
// Bump it whenever conversion semantics change.
const Version = "1"

// Checkpoint records the outcome of one conversion action.
type Checkpoint struct {
	Version    string    `json:"version"`
	Action     string    `json:"action"` // e.g. "convert:po->csv"
	InputPath  string    `json:"input_path"`
	InputHash  string    `json:"input_hash"`
	OutputPath string    `json:"output_path"`
	OutputHash string    `json:"output_hash"`
	CreatedAt  time.Time `json:"created_at"`
}

// Store keeps checkpoints under a directory.
type Store struct {
	Dir string
}

// NewStore creates (if needed) a checkpoint store rooted at dir.
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{Dir: dir}, nil
}

// HashContent hashes file content for change detection.
func HashContent(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Path returns the checkpoint file location for an action/input pair.
func (s *Store) Path(action, inputPath string) string {
	sum := sha256.Sum256([]byte(action + "\x00" + inputPath))
	return filepath.Join(s.Dir, hex.EncodeToString(sum[:16])+".json")
}

// ErrConflict is returned when a checkpoint exists but was recorded by a
// different converter version; the caller must verify before proceeding.
var ErrConflict = errors.New("checkpoint version conflict")

// Conflict describes a version mismatch between a stored checkpoint and the
// current converter.
type Conflict struct {
	Checkpoint     *Checkpoint
	StoredVersion  string
	CurrentVersion string
	InputChanged   bool // input content differs from what the checkpoint saw
}

func (c *Conflict) Error() string {
	return fmt.Sprintf("checkpoint version conflict: stored=%s current=%s (input_changed=%t)",
		c.StoredVersion, c.CurrentVersion, c.InputChanged)
}

// Verify loads the checkpoint for an action/input pair. It returns:
//
//	(nil, nil, nil)      no checkpoint exists
//	(cp, nil, nil)       checkpoint matches the current version
//	(cp, conflict, nil)  checkpoint exists but conflicts; verify first
func (s *Store) Verify(action, inputPath string, inputContent []byte) (*Checkpoint, *Conflict, error) {
	data, err := os.ReadFile(s.Path(action, inputPath))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var cp Checkpoint
	if err := json.Unmarshal(data, &cp); err != nil {
		return nil, nil, fmt.Errorf("corrupt checkpoint: %w", err)
	}
	if cp.Version != Version {
		return &cp, &Conflict{
			Checkpoint:     &cp,
			StoredVersion:  cp.Version,
			CurrentVersion: Version,
			InputChanged:   cp.InputHash != HashContent(inputContent),
		}, nil
	}
	return &cp, nil, nil
}

// Record stores a checkpoint for an action/input pair.
func (s *Store) Record(cp Checkpoint) error {
	cp.Version = Version
	cp.CreatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.Path(cp.Action, cp.InputPath), data, 0o644)
}
