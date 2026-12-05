package rrm

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrNotFound 表示目标实体不存在。
var ErrNotFound = errors.New("rrm: not found")

// Store 抽象 Manager 状态的持久化，默认使用 JSON 文件实现。
type Store interface {
	Load() (*snapshot, error)
	Save(*snapshot) error
}

// FileStore 把状态写到单个 JSON 文件，写入采用临时文件 + 重命名的原子方式。
type FileStore struct {
	Path string
}

func NewFileStore(path string) *FileStore {
	return &FileStore{Path: path}
}

func (f *FileStore) Load() (*snapshot, error) {
	data, err := os.ReadFile(f.Path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return newSnapshot(), nil
		}
		return nil, err
	}
	var s snapshot
	if len(data) == 0 {
		return newSnapshot(), nil
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	s.ensureMaps()
	return &s, nil
}

func (f *FileStore) Save(s *snapshot) error {
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := f.Path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, f.Path)
}

// MemoryStore 用于测试与可复现样例，不接触磁盘。
type MemoryStore struct {
	Data *snapshot
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{Data: newSnapshot()}
}

func (m *MemoryStore) Load() (*snapshot, error) {
	if m.Data == nil {
		return newSnapshot(), nil
	}
	m.Data.ensureMaps()
	return m.Data, nil
}

func (m *MemoryStore) Save(s *snapshot) error {
	m.Data = s
	return nil
}

func newSnapshot() *snapshot {
	s := &snapshot{}
	s.ensureMaps()
	return s
}

func (s *snapshot) ensureMaps() {
	if s.Points == nil {
		s.Points = map[string]*ReturnPoint{}
	}
	if s.Progress == nil {
		s.Progress = map[string]*ReadingProgress{}
	}
	if s.Snapshots == nil {
		s.Snapshots = map[string]*RestoreSnapshot{}
	}
	if s.Counters == nil {
		s.Counters = map[string]int{}
	}
	if s.Book != nil && s.Book.Chapters == nil {
		s.Book.Chapters = map[string]*Chapter{}
	}
}
