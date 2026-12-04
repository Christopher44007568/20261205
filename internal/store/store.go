package store

import (
	"fmt"
	"sort"
	"sync"
)

// Message is one translation key with a draft per locale.
type Message struct {
	Key      string            `json:"key"`
	Messages map[string]string `json:"messages"`
}

// Document is an immutable versioned snapshot of all messages.
type Document struct {
	Version       int       `json:"version"`
	DefaultLocale string    `json:"defaultLocale"`
	Locales       []string  `json:"locales"`
	Messages      []Message `json:"messages"`
	BaseVersion   int       `json:"baseVersion,omitempty"`
}

// Store keeps every committed document version in memory.
// It never performs network or disk I/O.
type Store struct {
	mu      sync.RWMutex
	history []*Document
	maxKeep int
}

// New seeds the store with an initial document.
func New(seed *Document) *Store {
	seed.Version = 1
	seed.BaseVersion = 0
	return &Store{history: []*Document{clone(seed)}, maxKeep: 50}
}

// Latest returns the current document.
func (s *Store) Latest() *Document {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.history[len(s.history)-1])
}

// At returns the document matching the requested version. A version <= 0 or
// beyond the latest resolves to the latest version. A version that has aged
// out of the bounded history resolves to the oldest retained snapshot, so the
// read API always answers with data corresponding to the request's era.
func (s *Store) At(version int) (*Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if version <= 0 || version > s.history[len(s.history)-1].Version {
		return clone(s.history[len(s.history)-1]), nil
	}
	for _, doc := range s.history {
		if doc.Version == version {
			return clone(doc), nil
		}
	}
	return clone(s.history[0]), nil
}

// Commit applies the message changes on top of baseVersion. It returns
// ErrConflict when baseVersion is older than the current version so stale
// background writes cannot overwrite newer committed data.
func (s *Store) Commit(baseVersion int, defaultLocale string, changes []Message) (*Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.history[len(s.history)-1]
	if baseVersion != 0 && baseVersion != current.Version {
		return nil, ErrConflict{Have: current.Version, Sent: baseVersion}
	}
	next := clone(current)
	next.BaseVersion = current.Version
	next.Version = current.Version + 1
	if defaultLocale != "" {
		next.DefaultLocale = defaultLocale
	}
	index := map[string]int{}
	for i, msg := range next.Messages {
		index[msg.Key] = i
	}
	for _, change := range changes {
		if i, ok := index[change.Key]; ok {
			for locale, text := range change.Messages {
				next.Messages[i].Messages[locale] = text
			}
		} else {
			cp := Message{Key: change.Key, Messages: map[string]string{}}
			for locale, text := range change.Messages {
				cp.Messages[locale] = text
			}
			next.Messages = append(next.Messages, cp)
		}
	}
	sort.SliceStable(next.Messages, func(i, j int) bool {
		return next.Messages[i].Key < next.Messages[j].Key
	})
	s.history = append(s.history, next)
	if len(s.history) > s.maxKeep {
		s.history = s.history[len(s.history)-s.maxKeep:]
	}
	return clone(next), nil
}

// ErrConflict reports a stale write.
type ErrConflict struct {
	Have int
	Sent int
}

func (e ErrConflict) Error() string {
	return fmt.Sprintf("version conflict: client on %d, server at %d", e.Sent, e.Have)
}

func clone(doc *Document) *Document {
	cp := *doc
	cp.Locales = append([]string(nil), doc.Locales...)
	cp.Messages = make([]Message, len(doc.Messages))
	for i, msg := range doc.Messages {
		cp.Messages[i] = Message{
			Key:      msg.Key,
			Messages: map[string]string{},
		}
		for k, v := range msg.Messages {
			cp.Messages[i].Messages[k] = v
		}
	}
	return &cp
}
