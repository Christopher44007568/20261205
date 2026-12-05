package cards

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// Store holds the locked mock snapshots for every target. Records are seeded
// once and treated as immutable; refresh only bumps the target revision so
// the browser can observe an explicit refresh without the server ever
// touching the page selection.
type Store struct {
	mu        sync.RWMutex
	targets   []Target
	cards     map[string][]Card
	revisions map[string]int
	requests  atomic.Uint64
}

// NewStore builds the store from the generated seed data.
func NewStore() *Store {
	targets := make([]Target, len(SeedTargets))
	copy(targets, SeedTargets)

	cards := make(map[string][]Card, len(SeedCards))
	for targetID, seed := range SeedCards {
		records := make([]Card, len(seed))
		copy(records, seed)
		cards[targetID] = records
	}

	revisions := make(map[string]int, len(targets))
	for _, target := range targets {
		revisions[target.ID] = 1
	}

	return &Store{targets: targets, cards: cards, revisions: revisions}
}

// Targets returns the target metadata in stable seed order.
func (s *Store) Targets() []Target {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Target, len(s.targets))
	copy(out, s.targets)
	return out
}

// Target returns the metadata for one target.
func (s *Store) Target(id string) (Target, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, target := range s.targets {
		if target.ID == id {
			return target, true
		}
	}
	return Target{}, false
}

// Revision returns the current locked revision for a target.
func (s *Store) Revision(id string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.revisions[id]
}

// BumpRevision records an explicit refresh of the target snapshot.
func (s *Store) BumpRevision(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revisions[id]++
	return s.revisions[id]
}

// NextRequestID returns the process-wide monotonic request number used in
// response envelopes (mirrors the mock contract's req-N ids).
func (s *Store) NextRequestID() string {
	return fmt.Sprintf("req-%d", s.requests.Add(1))
}

// CardsFor returns a copy of the target records with page-aligned image
// descriptors and a fresh updatedAt stamp. The slice and nested metric/tag
// slices are copied so callers cannot mutate the locked seed.
func (s *Store) CardsFor(targetID string) []Card {
	s.mu.RLock()
	seed := s.cards[targetID]
	revision := s.revisions[targetID]
	s.mu.RUnlock()

	stamp := nowUTC().Format("2006-01-02T15:04:05Z")
	out := make([]Card, len(seed))
	for i, card := range seed {
		cp := card
		cp.Metrics = append([]Metric(nil), card.Metrics...)
		cp.Tags = append([]string(nil), card.Tags...)
		cp.Image = CardImage{
			Src:    ImageURL(targetID, card.ID, 640, 360),
			Alt:    fmt.Sprintf("%s 的固定比例示意图", card.Title),
			Width:  640,
			Height: 360,
			Ratio:  "16 / 9",
		}
		cp.UpdatedAt = stamp
		_ = revision
		out[i] = cp
	}
	return out
}

// FindCard locates one stable card inside a target's locked records.
func (s *Store) FindCard(targetID, cardID string) (Card, bool) {
	for _, card := range s.CardsFor(targetID) {
		if card.ID == cardID {
			return card, true
		}
	}
	return Card{}, false
}

// ImageURL builds the same-origin image endpoint URL used by card payloads.
func ImageURL(targetID, cardID string, width, height int) string {
	return fmt.Sprintf("/api/card-image?target=%s&id=%s&width=%d&height=%d",
		targetID, cardID, width, height)
}

// Delay sleeps for the requested mock latency, clamped to a safe range so
// automated checks can exercise late responses without hanging the server.
func Delay(delayMS int) {
	if delayMS <= 0 {
		return
	}
	if delayMS > 5000 {
		delayMS = 5000
	}
	time.Sleep(time.Duration(delayMS) * time.Millisecond)
}
