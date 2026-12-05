package store

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Proof struct {
	Persisted   bool      `json:"persisted"`
	ReadBack    bool      `json:"readBack"`
	RunID       string    `json:"runId"`
	Artifact    string    `json:"artifact"`
	Bytes       int64     `json:"bytes"`
	SHA256      string    `json:"sha256"`
	PersistedAt time.Time `json:"persistedAt"`
}

type Record struct {
	RunID           string          `json:"runId"`
	ClientRequestID string          `json:"clientRequestId,omitempty"`
	CreatedAt       time.Time       `json:"createdAt"`
	RequestVersion  string          `json:"requestVersion,omitempty"`
	Request         json.RawMessage `json:"request,omitempty"`
	Result          json.RawMessage `json:"result"`
	Proof           Proof           `json:"proof"`
}

type Store struct {
	dir         string
	artifactDir string
}

func New(dir, artifactDir string) (*Store, error) {
	if dir == "" {
		dir = filepath.Join("var", "font-fallback-runs")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create run store: %w", err)
	}
	if artifactDir == "" {
		artifactDir = dir
	}
	return &Store{dir: dir, artifactDir: filepath.ToSlash(artifactDir)}, nil
}

func NewRunID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("ffr-%d-%s", time.Now().UnixNano(), hex.EncodeToString(b[:]))
}

func (s *Store) Save(runID, clientRequestID, requestVersion string, request any, result any) (*Proof, *Record, error) {
	if !validRunID(runID) {
		return nil, nil, fmt.Errorf("invalid run id %q", runID)
	}
	requestRaw, err := json.Marshal(request)
	if err != nil {
		return nil, nil, fmt.Errorf("encode request: %w", err)
	}
	resultRaw, err := json.Marshal(result)
	if err != nil {
		return nil, nil, fmt.Errorf("encode result: %w", err)
	}
	now := time.Now().UTC()
	resultSum := sha256.Sum256(resultRaw)
	proof := Proof{
		Persisted:   true,
		ReadBack:    true,
		RunID:       runID,
		Artifact:    strings.TrimPrefix(filepath.ToSlash(filepath.Join(s.artifactDir, runID+".json")), "./"),
		Bytes:       int64(len(resultRaw)),
		SHA256:      hex.EncodeToString(resultSum[:]),
		PersistedAt: now,
	}
	record := Record{
		RunID:           runID,
		ClientRequestID: clientRequestID,
		CreatedAt:       now,
		RequestVersion:  requestVersion,
		Request:         requestRaw,
		Result:          resultRaw,
		Proof:           proof,
	}
	payload, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("encode run record: %w", err)
	}
	tmp, err := os.CreateTemp(s.dir, ".run-*.tmp")
	if err != nil {
		return nil, nil, fmt.Errorf("create temp run file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return nil, nil, fmt.Errorf("write run file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return nil, nil, fmt.Errorf("sync run file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, nil, fmt.Errorf("close run file: %w", err)
	}
	target := filepath.Join(s.dir, runID+".json")
	if err := os.Rename(tmpName, target); err != nil {
		return nil, nil, fmt.Errorf("rename run file: %w", err)
	}
	if dir, err := os.Open(s.dir); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}

	readBack, err := os.ReadFile(target)
	if err != nil {
		return nil, nil, fmt.Errorf("read back run file: %w", err)
	}
	if !bytes.Equal(readBack, payload) {
		return nil, nil, fmt.Errorf("run artifact checksum mismatch after read-back")
	}
	var verified Record
	if err := json.Unmarshal(readBack, &verified); err != nil {
		return nil, nil, fmt.Errorf("verify persisted run record: %w", err)
	}
	if verified.Proof.RunID != runID || !verified.Proof.Persisted || !verified.Proof.ReadBack {
		return nil, nil, fmt.Errorf("persisted run record proof invalid")
	}
	record.Proof = proof
	return &proof, &record, nil
}

func (s *Store) ReadRun(runID string) ([]byte, error) {
	if !validRunID(runID) {
		return nil, fmt.Errorf("invalid run id")
	}
	return os.ReadFile(filepath.Join(s.dir, runID+".json"))
}

func validRunID(id string) bool {
	if id == "" || len(id) > 128 || strings.ContainsAny(id, `/\..`) {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
