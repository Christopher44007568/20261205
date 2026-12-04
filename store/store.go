package store

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"

	"shortcut-hinter/assets"
	"shortcut-hinter/internal/model"
)

// Store 负责本地数据加载与用户状态持久化，全部数据保存在本地磁盘。
type Store struct {
	dataDir string
}

func New(dataDir string) *Store {
	return &Store{dataDir: dataDir}
}

// loadJSON 优先读取磁盘文件（可被本地修改），缺失时回退到内置 embed 数据。
func (s *Store) loadJSON(rel string, v any) error {
	diskPath := filepath.Join(s.dataDir, rel)
	if data, err := os.ReadFile(diskPath); err == nil {
		return json.Unmarshal(data, v)
	}
	data, err := fs.ReadFile(assets.FS, filepath.ToSlash(filepath.Join("data", rel)))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func (s *Store) LoadLayouts() ([]model.Layout, error) {
	entries, err := fs.ReadDir(assets.FS, "data/layouts")
	if err != nil {
		return nil, err
	}
	var layouts []model.Layout
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var ly model.Layout
		if err := s.loadJSON(filepath.Join("layouts", entry.Name()), &ly); err != nil {
			return nil, err
		}
		layouts = append(layouts, ly)
	}
	return layouts, nil
}

func (s *Store) LoadKeymap() (*model.Keymap, error) {
	var km model.Keymap
	if err := s.loadJSON("keymap.json", &km); err != nil {
		return nil, err
	}
	return &km, nil
}

func (s *Store) LoadReserved() ([]model.ReservedCombo, error) {
	var reserved []model.ReservedCombo
	if err := s.loadJSON("reserved.json", &reserved); err != nil {
		return nil, err
	}
	return reserved, nil
}

func (s *Store) LoadMessages() (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	entries, err := fs.ReadDir(assets.FS, "data/i18n")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		var dict map[string]string
		rel := filepath.Join("i18n", entry.Name())
		if err := s.loadJSON(rel, &dict); err != nil {
			return nil, err
		}
		lang := entry.Name()[:len(entry.Name())-len(".json")]
		out[lang] = dict
	}
	return out, nil
}

// State 是仅保存在本地的用户可变状态。
type State struct {
	HintOverrides map[string]map[string]string `json:"hintOverrides"`
	Prefs         Prefs                        `json:"prefs"`
}

// Prefs 记录最近一次界面选择，恢复时自动回到原上下文。
type Prefs struct {
	LayoutID  string `json:"layoutId"`
	Language  string `json:"language"`
	IMEActive bool   `json:"imeActive"`
	Scope     string `json:"scope"`
	DialogID  string `json:"dialogId,omitempty"`
}

func (s *Store) statePath() string {
	return filepath.Join(s.dataDir, "state.json")
}

func (s *Store) LoadState() State {
	var st State
	data, err := os.ReadFile(s.statePath())
	if err != nil {
		return State{HintOverrides: map[string]map[string]string{}}
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return State{HintOverrides: map[string]map[string]string{}}
	}
	if st.HintOverrides == nil {
		st.HintOverrides = map[string]map[string]string{}
	}
	return st
}

func (s *Store) SaveState(st State) error {
	if err := os.MkdirAll(s.dataDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.statePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.statePath())
}
