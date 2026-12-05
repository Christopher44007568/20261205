package inherit

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"lang-preference-inheritor/internal/locale"
)

const (
	fileSessions = "anonymous_sessions.json"
	fileDevices  = "device_regions.json"
	fileAccounts = "accounts.json"
	fileLegacy   = "legacy_settings.json"
	fileState    = "runtime-state.json"
	dirI18n      = "i18n"
)

// SourceFile is the on-disk envelope for one local source.
type SourceFile struct {
	Records []SourceRecord `json:"records"`
}

// LegacyFile is the on-disk envelope for old settings.
type LegacyFile struct {
	Records []LegacySetting `json:"records"`
}

// RuntimeState is the mutable local backend state: version, current usable
// preference, per-item confirmations, tasks, write-back audit and history.
type RuntimeState struct {
	StoreVersion     int                      `json:"store_version"`
	Current          *Preference              `json:"current,omitempty"`
	Confirmations    map[string]Resolution    `json:"confirmations"`
	Tasks            []TaskRecord             `json:"tasks"`
	Writebacks       []WritebackRecord        `json:"writebacks"`
	MigrationHistory []MigrationHistoryRecord `json:"migration_history"`
	UpdatedAt        time.Time                `json:"updated_at"`
}

// Store persists all account profiles, source choices, legacy settings and
// runtime state as local JSON files. All operations are mutex-serialized.
type Store struct {
	dir string
	mu  sync.Mutex

	sessions SourceFile
	devices  SourceFile
	accounts SourceFile
	legacy   LegacyFile
	state    RuntimeState
}

// NewStore opens (or seeds) the local data directory.
func NewStore(dir string) (*Store, error) {
	if dir == "" {
		dir = "data"
	}
	if err := os.MkdirAll(filepath.Join(dir, dirI18n), 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{dir: dir}
	seed := DefaultSeed()
	if err := s.loadOrSeed(filepath.Join(dir, fileSessions), &s.sessions, SourceFile{Records: seed.Sessions}); err != nil {
		return nil, err
	}
	if err := s.loadOrSeed(filepath.Join(dir, fileDevices), &s.devices, SourceFile{Records: seed.Devices}); err != nil {
		return nil, err
	}
	if err := s.loadOrSeed(filepath.Join(dir, fileAccounts), &s.accounts, SourceFile{Records: seed.Accounts}); err != nil {
		return nil, err
	}
	if err := s.loadOrSeed(filepath.Join(dir, fileLegacy), &s.legacy, LegacyFile{Records: seed.Legacy}); err != nil {
		return nil, err
	}
	if err := s.loadState(); err != nil {
		return nil, err
	}
	if s.state.Confirmations == nil {
		s.state.Confirmations = map[string]Resolution{}
	}
	if s.state.StoreVersion <= 0 {
		s.state.StoreVersion = 1
	}
	if s.state.Current == nil {
		s.state.Current = preferenceFromAccount(s.accounts.Records, s.state.StoreVersion)
	}
	return s, nil
}

func preferenceFromAccount(accounts []SourceRecord, version int) *Preference {
	for _, rec := range accounts {
		if rec.Source == SourceAccount && rec.Locale != "" {
			return &Preference{
				OwnerID: rec.OwnerID, Language: rec.Locale,
				DisplayName: locale.DisplayName(rec.Locale), Direction: locale.Direction(rec.Locale),
				Fallback: rec.Fallback, Source: "account_seed", UpdatedAt: rec.UpdatedAt,
				StoreVersion: version,
			}
		}
	}
	return nil
}

func (s *Store) loadOrSeed(path string, dst any, seed any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := writeJSONAtomic(path, seed); err != nil {
			return err
		}
		seeded, err := json.Marshal(seed)
		if err != nil {
			return err
		}
		return json.Unmarshal(seeded, dst)
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

func (s *Store) loadState() error {
	path := filepath.Join(s.dir, fileState)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.state = RuntimeState{StoreVersion: 1, Confirmations: map[string]Resolution{}}
		return s.persistStateLocked()
	}
	if err != nil {
		return fmt.Errorf("read state: %w", err)
	}
	if err := json.Unmarshal(data, &s.state); err != nil {
		return fmt.Errorf("parse state: %w", err)
	}
	return nil
}

// Dir returns the data directory.
func (s *Store) Dir() string { return s.dir }

// Snapshot returns copies of the local source data and runtime state.
func (s *Store) Snapshot() (SeedData, RuntimeState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return SeedData{
		Sessions: append([]SourceRecord(nil), s.sessions.Records...),
		Devices:  append([]SourceRecord(nil), s.devices.Records...),
		Accounts: append([]SourceRecord(nil), s.accounts.Records...),
		Legacy:   append([]LegacySetting(nil), s.legacy.Records...),
	}, cloneState(s.state)
}

func cloneState(in RuntimeState) RuntimeState {
	out := in
	out.Confirmations = map[string]Resolution{}
	for k, v := range in.Confirmations {
		out.Confirmations[k] = v
	}
	out.Tasks = append([]TaskRecord(nil), in.Tasks...)
	out.Writebacks = append([]WritebackRecord(nil), in.Writebacks...)
	out.MigrationHistory = append([]MigrationHistoryRecord(nil), in.MigrationHistory...)
	if in.Current != nil {
		cur := *in.Current
		out.Current = &cur
	}
	return out
}

// I18nBundle loads a local multilingual resource bundle.
func (s *Store) I18nBundle(canonical string) (map[string]string, error) {
	path := filepath.Join(s.dir, dirI18n, canonical+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	bundle := map[string]string{}
	if err := json.Unmarshal(data, &bundle); err != nil {
		return nil, err
	}
	return bundle, nil
}

// I18nLanguages lists bundle files present locally.
func (s *Store) I18nLanguages() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.dir, dirI18n))
	if err != nil {
		return nil, err
	}
	var codes []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".json" {
			codes = append(codes, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	return codes, nil
}

// Reset restores the pristine seed baseline and clears runtime state.
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	seed := DefaultSeed()
	s.sessions = SourceFile{Records: seed.Sessions}
	s.devices = SourceFile{Records: seed.Devices}
	s.accounts = SourceFile{Records: seed.Accounts}
	s.legacy = LegacyFile{Records: seed.Legacy}
	s.state = RuntimeState{StoreVersion: 1, Confirmations: map[string]Resolution{}}
	s.state.Current = preferenceFromAccount(s.accounts.Records, 1)
	if err := s.persistSourcesLocked(); err != nil {
		return err
	}
	return s.persistStateLocked()
}

func (s *Store) persistSourcesLocked() error {
	if err := writeJSONAtomic(filepath.Join(s.dir, fileSessions), s.sessions); err != nil {
		return err
	}
	if err := writeJSONAtomic(filepath.Join(s.dir, fileDevices), s.devices); err != nil {
		return err
	}
	if err := writeJSONAtomic(filepath.Join(s.dir, fileAccounts), s.accounts); err != nil {
		return err
	}
	return writeJSONAtomic(filepath.Join(s.dir, fileLegacy), s.legacy)
}

func (s *Store) persistStateLocked() error {
	s.state.UpdatedAt = time.Now()
	return writeJSONAtomic(filepath.Join(s.dir, fileState), s.state)
}

func newID(prefix string) string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(b)
}

func writeJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
