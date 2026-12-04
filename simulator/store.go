package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// SourceRecord is one observed request origin. Records are appended to a
// local JSONL file so they survive process restarts and can be retried.
type SourceRecord struct {
	ID        string            `json:"id"`
	At        time.Time         `json:"at"`
	Origin    string            `json:"origin"`
	TabID     string            `json:"tabId"`
	Method    string            `json:"method"`
	Path      string            `json:"path"`
	Query     map[string]string `json:"query,omitempty"`
	Attempt   int               `json:"attempt"`
	FailUntil int               `json:"failUntil"`
	Status    int               `json:"status"`
	Result    string            `json:"result"`
	Note      string            `json:"note,omitempty"`
}

// Store keeps the request-source ledger on local disk.
type Store struct {
	mu       sync.Mutex
	path     string
	records  []SourceRecord
	failSeen map[string]int
}

func OpenStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create store dir: %w", err)
	}
	s := &Store{path: path, failSeen: map[string]int{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	for _, line := range splitLines(data) {
		var rec SourceRecord
		if err := json.Unmarshal(line, &rec); err != nil {
			continue // skip a corrupted ledger line rather than crash
		}
		s.records = append(s.records, rec)
		if rec.Result == "failed" {
			s.failSeen[rec.Origin]++
		}
	}
	return s, nil
}

func (s *Store) Append(rec SourceRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return err
	}
	s.records = append(s.records, rec)
	if rec.Result == "failed" {
		s.failSeen[rec.Origin]++
	}
	return nil
}

func (s *Store) FailCount(origin string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failSeen[origin]
}

func (s *Store) All() []SourceRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]SourceRecord, len(s.records))
	copy(out, s.records)
	return out
}

func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.WriteFile(s.path, nil, 0o644); err != nil {
		return err
	}
	s.records = nil
	s.failSeen = map[string]int{}
	return nil
}

func splitLines(data []byte) [][]byte {
	var lines [][]byte
	start := 0
	for i, b := range data {
		if b == '\n' {
			if i > start {
				lines = append(lines, data[start:i])
			}
			start = i + 1
		}
	}
	if start < len(data) {
		lines = append(lines, data[start:])
	}
	return lines
}
