package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Store 保存“键盘演示动作编排器”的全部版本，按版本区分返回。
type Store struct {
	mu       sync.RWMutex
	versions map[string]*ActionSet
	current  string
	seq      int
}

func NewStore() *Store {
	return &Store{versions: map[string]*ActionSet{}}
}

// checkpointOf 由动作内容计算检查点，供导入旧数据时核对。
func checkpointOf(a *ActionSet) string {
	raw, _ := json.Marshal(a.Steps)
	sum := sha1.Sum(raw)
	return hex.EncodeToString(sum[:8])
}

// Put 以新版本写入动作集，版本号与检查点由服务端生成。
func (s *Store) Put(a ActionSet) *ActionSet {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	a.Version = fmt.Sprintf("v%d", s.seq)
	a.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	a.Checkpoint = checkpointOf(&a)
	stored := a
	s.versions[a.Version] = &stored
	s.current = a.Version
	cp := stored
	return &cp
}

// Get 按版本读取；version 为空时返回当前版本。
func (s *Store) Get(version string) (*ActionSet, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if version == "" {
		version = s.current
	}
	a, ok := s.versions[version]
	if !ok {
		return nil, false
	}
	cp := *a
	return &cp, true
}

// Current 返回当前版本号。
func (s *Store) Current() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

// Versions 列出全部版本号，便于核对。
func (s *Store) Versions() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.versions))
	for v := range s.versions {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// seed 预置两个版本的演示数据，作为可核对依据。
func (s *Store) seed() {
	s.Put(ActionSet{
		Name: "键盘演示动作编排器",
		Steps: []Step{
			{ID: "s1", Type: StepFocus, Selector: "#field-name"},
			{ID: "s2", Type: StepInput, Selector: "#field-name", Value: "键盘用户"},
			{ID: "s3", Type: StepShortcut, Selector: "body", Keys: []string{"Control", "Enter"}},
		},
	})
	s.Put(ActionSet{
		Name: "键盘演示动作编排器",
		Steps: []Step{
			{ID: "s1", Type: StepFocus, Selector: "#field-name"},
			{ID: "s2", Type: StepInput, Selector: "#field-name", Value: "键盘用户"},
			{ID: "s3", Type: StepPopup, Selector: "#help-dialog", PopupState: "open"},
			{ID: "s4", Type: StepPopup, Selector: "#help-dialog", PopupState: "closed"},
			{ID: "s5", Type: StepShortcut, Selector: "body", Keys: []string{"Control", "Enter"}},
			{ID: "s6", Type: StepFocus, Selector: "#btn-submit", Danger: true},
		},
	})
}
