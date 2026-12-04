package server

import (
	"errors"
	"sync"
	"time"
)

// ErrDraftNotFound 表示没有已保存的草稿。
var ErrDraftNotFound = errors.New("draft not found")

// Draft 是用户在校验界面中尚未提交的编辑状态。
// 草稿只能通过显式的 /api/drafts 接口读写；校验接口不会触碰它。
type Draft struct {
	UpdatedAt time.Time `json:"updatedAt"`
	Data      DraftData `json:"data"`
}

// DraftData 保存用户选择的文件与编辑器内容。
type DraftData struct {
	BaseName string         `json:"baseName"`
	Base     string         `json:"base"`
	Packages []DraftPackage `json:"packages"`
}

// DraftPackage 是草稿中的单个资源包条目。
type DraftPackage struct {
	Name     string `json:"name"`
	Language string `json:"language"`
	Content  string `json:"content"`
}

// DraftStore 持久化单个工作草稿。
// 与审计日志分离：保存为独立互斥锁保护的独立数据结构，
// 校验路径完全不引用本类型。
type DraftStore struct {
	mu    sync.RWMutex
	draft *Draft
}

func NewDraftStore() *DraftStore {
	return &DraftStore{}
}

func (s *DraftStore) Save(data DraftData) Draft {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := Draft{UpdatedAt: time.Now().UTC(), Data: data}
	s.draft = &d
	return d
}

func (s *DraftStore) Get() (Draft, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.draft == nil {
		return Draft{}, ErrDraftNotFound
	}
	return *s.draft, nil
}

func (s *DraftStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.draft = nil
}
