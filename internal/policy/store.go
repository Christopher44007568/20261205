package policy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store owns the active policy and guarantees that a failed import never leaves
// a partially applied policy behind.
type Store struct {
	mu       sync.RWMutex
	path     string
	active   Policy
	original Policy
	themes   []Theme
}

// NewStore loads (or seeds) the policy file at path and registers the
// read-only local themes.
func NewStore(path string, themes []Theme) (*Store, error) {
	s := &Store{path: path, themes: themes}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &s.active); err != nil {
			return nil, fmt.Errorf("parse policy file: %w", err)
		}
		if issues := Validate(s.active); len(issues) > 0 {
			return nil, fmt.Errorf("stored policy is invalid: %s", issues[0].Message)
		}
	case errors.Is(err, os.ErrNotExist):
		s.active = DefaultPolicy()
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	s.original = s.active
	return s, nil
}

// Active returns a copy of the current policy.
func (s *Store) Active() Policy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active
}

// Themes returns the read-only local theme list.
func (s *Store) Themes() []Theme {
	return s.themes
}

// Replace validates and atomically installs a new policy. The file on disk is
// written via a temp-file rename so readers never observe a half-written file.
func (s *Store) Replace(next Policy) (Policy, []Issue, error) {
	if issues := Validate(next); len(issues) > 0 {
		// Nothing is mutated: the old strategy stays fully in effect.
		return s.Active(), issues, errors.New("policy validation failed")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next.Version = s.active.Version + 1
	next.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.writeAtomic(next); err != nil {
		return s.active, nil, err
	}
	s.active = next
	return s.active, nil, nil
}

// Import parses a candidate document and either applies it completely or keeps
// the previous policy byte-for-byte when any step fails.
func (s *Store) Import(raw []byte) (Policy, []Issue, error) {
	var candidate Policy
	if err := json.Unmarshal(raw, &candidate); err != nil {
		return s.Active(), nil, fmt.Errorf("invalid policy document: %w", err)
	}
	if issues := Validate(candidate); len(issues) > 0 {
		return s.Active(), issues, errors.New("imported policy failed validation")
	}
	return s.Replace(candidate)
}

// Reset restores the policy originally loaded at startup.
func (s *Store) Reset() (Policy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reset := s.original
	reset.Version = s.active.Version + 1
	reset.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.writeAtomic(reset); err != nil {
		return s.active, err
	}
	s.active = reset
	return s.active, nil
}

func (s *Store) persistLocked() error {
	return s.writeAtomic(s.active)
}

func (s *Store) writeAtomic(p Policy) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// DefaultPolicy is the seed strategy used on first launch.
func DefaultPolicy() Policy {
	return Policy{
		Version:      1,
		Name:         "baseline",
		Default:      Ring{Color: "#1d4ed8", Width: 3, Offset: 2, Opacity: 100, Style: "solid", ContrastMin: 3.0},
		Keyboard:     Ring{Color: "#1d4ed8", Width: 3, Offset: 2, Opacity: 100, Style: "solid", ContrastMin: 3.0},
		Mouse:        Ring{Color: "#1d4ed8", Width: 2, Offset: 2, Opacity: 80, Style: "solid", ContrastMin: 3.0},
		Touch:        Ring{Color: "#1d4ed8", Width: 4, Offset: 4, Opacity: 100, Style: "solid", ContrastMin: 3.0},
		HighContrast: Ring{Color: "#ffffff", Width: 3, Offset: 2, Opacity: 100, Style: "solid", ContrastMin: 7.0},
		PreviewOnly:  false,
		UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
	}
}

// DefaultThemes are local, immutable production themes.
func DefaultThemes() []Theme {
	return []Theme{
		{ID: "light", Name: "Light production", Surface: "#ffffff", Text: "#111827", Production: true, FocusColor: "#1d4ed8"},
		{ID: "dark", Name: "Dark production", Surface: "#0f172a", Text: "#e2e8f0", Production: true, FocusColor: "#60a5fa"},
		{ID: "hc", Name: "High contrast production", Surface: "#000000", Text: "#ffffff", Production: true, FocusColor: "#ffff00"},
	}
}
