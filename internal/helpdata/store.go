// Package helpdata 提供“长说明渐进展开器”的本地数据模拟：
// 记录按调用先后返回，异常时给出可读原因，并保留内容版本历史
// 以便旧搜索命中重新验证、冲突版本并列核查。
package helpdata

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Section 是长说明中的一个内容块（摘要/示例/限制/关联设置等）。
type Section struct {
	Kind    string `json:"kind"` // summary | example | restriction | related
	Title   string `json:"title"`
	Body    string `json:"body"`
	Setting string `json:"setting,omitempty"` // related 类型时指向的设置字段
}

// RecordVersion 是某字段说明的一个内容版本。
type RecordVersion struct {
	Version  int       `json:"version"`
	Updated  time.Time `json:"updated"`
	Summary  string    `json:"summary"`
	Sections []Section `json:"sections"`
}

// Record 是一个设置字段的长说明，含全部历史版本。
type Record struct {
	FieldID  string          `json:"fieldId"`
	Label    string          `json:"label"`
	Versions []RecordVersion `json:"versions"`
}

// Latest 返回当前最新版本。
func (r *Record) Latest() RecordVersion { return r.Versions[len(r.Versions)-1] }

// Version 取指定版本；不存在时 ok=false。
func (r *Record) Version(v int) (RecordVersion, bool) {
	for _, rv := range r.Versions {
		if rv.Version == v {
			return rv, true
		}
	}
	return RecordVersion{}, false
}

// CallEvent 记录一次模拟器调用，保证“按调用先后返回记录”可核查。
type CallEvent struct {
	Seq     int       `json:"seq"`
	At      time.Time `json:"at"`
	Op      string    `json:"op"` // next | field | bump
	FieldID string    `json:"fieldId,omitempty"`
	OK      bool      `json:"ok"`
	Reason  string    `json:"reason,omitempty"`
}

// APIError 是带可读原因的异常返回。
type APIError struct {
	Reason string `json:"reason"`
	Op     string `json:"op"`
}

func (e *APIError) Error() string { return fmt.Sprintf("%s: %s", e.Op, e.Reason) }

var (
	ErrQueueEmpty   = errors.New("调用队列已耗尽：没有更多记录可返回")
	ErrUnknownField = errors.New("未知设置字段：本地帮助配置中不存在该字段的说明")
	ErrNoVersion    = errors.New("内容版本不存在：无法并列核查该版本")
)

// Store 是并发安全的本地帮助数据存储。
type Store struct {
	mu      sync.Mutex
	records map[string]*Record
	order   []string // 字段的稳定展示顺序
	queue   []string // “渐进展开器”按调用先后消费的记录队列
	events  []CallEvent
	seq     int
}

// NewStore 以给定记录构建存储；queueOrder 决定 next 调用的返回先后。
func NewStore(records []*Record, queueOrder []string) *Store {
	s := &Store{records: map[string]*Record{}}
	for _, r := range records {
		cp := *r
		s.records[r.FieldID] = &cp
		s.order = append(s.order, r.FieldID)
	}
	s.queue = append(s.queue, queueOrder...)
	return s
}

func (s *Store) log(op, fieldID string, ok bool, reason string) {
	s.seq++
	s.events = append(s.events, CallEvent{
		Seq: s.seq, At: time.Now(), Op: op, FieldID: fieldID, OK: ok, Reason: reason,
	})
}

// Next 按调用先后返回队列中的下一条记录；队列空时给出原因。
func (s *Store) Next() (*Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) == 0 {
		s.log("next", "", false, ErrQueueEmpty.Error())
		return nil, &APIError{Op: "next", Reason: ErrQueueEmpty.Error()}
	}
	id := s.queue[0]
	s.queue = s.queue[1:]
	rec, ok := s.records[id]
	if !ok {
		reason := fmt.Sprintf("%s：%q", ErrUnknownField.Error(), id)
		s.log("next", id, false, reason)
		return nil, &APIError{Op: "next", Reason: reason}
	}
	s.log("next", id, true, "")
	return rec, nil
}

// Field 返回字段说明；version>0 时取指定历史版本用于冲突并列核查。
func (s *Store) Field(fieldID string, version int) (*Record, *RecordVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[fieldID]
	if !ok {
		reason := fmt.Sprintf("%s：%q", ErrUnknownField.Error(), fieldID)
		s.log("field", fieldID, false, reason)
		return nil, nil, &APIError{Op: "field", Reason: reason}
	}
	rv := rec.Latest()
	if version > 0 {
		v, found := rec.Version(version)
		if !found {
			reason := fmt.Sprintf("%s：field=%q version=%d", ErrNoVersion.Error(), fieldID, version)
			s.log("field", fieldID, false, reason)
			return nil, nil, &APIError{Op: "field", Reason: reason}
		}
		rv = v
	}
	s.log("field", fieldID, true, "")
	return rec, &rv, nil
}

// Fields 按稳定顺序返回全部字段 ID。
func (s *Store) Fields() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.order...)
}

// Events 返回调用日志副本（按调用先后排列）。
func (s *Store) Events() []CallEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]CallEvent(nil), s.events...)
}

// Searchable 是供前端本地搜索的扁平索引项。
type Searchable struct {
	FieldID string `json:"fieldId"`
	Label   string `json:"label"`
	Version int    `json:"version"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Body    string `json:"body"`
}

// Index 导出当前最新版本的本地搜索索引。
func (s *Store) Index() []Searchable {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Searchable
	for _, id := range s.order {
		rec := s.records[id]
		latest := rec.Latest()
		out = append(out, Searchable{
			FieldID: id, Label: rec.Label, Version: latest.Version,
			Kind: "summary", Title: "摘要", Body: latest.Summary,
		})
		for _, sec := range latest.Sections {
			out = append(out, Searchable{
				FieldID: id, Label: rec.Label, Version: latest.Version,
				Kind: sec.Kind, Title: sec.Title, Body: sec.Body,
			})
		}
	}
	return out
}

// BumpVersion 为字段追加一个新内容版本（模拟内容更新，触发旧搜索命中重验）。
func (s *Store) BumpVersion(fieldID string, rv RecordVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[fieldID]
	if !ok {
		return &APIError{Op: "bump", Reason: fmt.Sprintf("%s：%q", ErrUnknownField.Error(), fieldID)}
	}
	rv.Version = rec.Latest().Version + 1
	if rv.Updated.IsZero() {
		rv.Updated = time.Now()
	}
	rec.Versions = append(rec.Versions, rv)
	s.log("bump", fieldID, true, "")
	return nil
}

// SortedVersions 返回字段的版本号列表（升序），供并列核查视图使用。
func (r *Record) SortedVersions() []int {
	out := make([]int, 0, len(r.Versions))
	for _, v := range r.Versions {
		out = append(out, v.Version)
	}
	sort.Ints(out)
	return out
}
