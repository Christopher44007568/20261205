package server

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// Record is one stored reading wake-lock record.
type Record struct {
	ID        string    `json:"id"`
	Action    string    `json:"action"`
	Duration  int       `json:"duration"`
	Note      string    `json:"note,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// BatchItem is a single entry of a batch request.
type BatchItem struct {
	ID       string `json:"id"`
	Action   string `json:"action"`
	Duration int    `json:"duration"`
	Note     string `json:"note,omitempty"`
}

// Contradiction describes two batch items that target the same record id
// with incompatible actions. Such inputs are rejected, never silently merged.
type Contradiction struct {
	ID      string   `json:"id"`
	Actions []string `json:"actions"`
	Reason  string   `json:"reason"`
}

// BatchResult is the response for a successful batch.
type BatchResult struct {
	Processed   []Record `json:"processed"`
	Duplicates  int      `json:"duplicates"`
	Contradicts int      `json:"contradicts"`
}

// ValidActions are the only accepted record actions.
var ValidActions = map[string]bool{
	"acquire": true,
	"release": true,
	"pause":   true,
}

// Store is a concurrency-safe in-memory record store.
type Store struct {
	mu      sync.Mutex
	records map[string]Record
	now     func() time.Time
}

func NewStore() *Store {
	return &Store{records: map[string]Record{}, now: time.Now}
}

func (s *Store) List() []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Record, 0, len(s.records))
	for _, rec := range s.records {
		out = append(out, rec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Validate checks a batch for malformed items and contradictory actions.
// It returns per-item validation errors keyed by index, and contradictions.
func Validate(items []BatchItem) (map[int]string, []Contradiction) {
	itemErrors := map[int]string{}
	seen := map[string][]int{}
	for i, item := range items {
		if item.ID == "" {
			itemErrors[i] = "id is required"
			continue
		}
		if !ValidActions[item.Action] {
			itemErrors[i] = fmt.Sprintf("unknown action %q", item.Action)
			continue
		}
		if item.Action == "acquire" && item.Duration <= 0 {
			itemErrors[i] = "duration must be positive for acquire"
			continue
		}
		seen[item.ID] = append(seen[item.ID], i)
	}

	var contradicts []Contradiction
	for id, indexes := range seen {
		actions := map[string]bool{}
		for _, idx := range indexes {
			actions[items[idx].Action] = true
		}
		if len(actions) > 1 {
			distinct := make([]string, 0, len(actions))
			for action := range actions {
				distinct = append(distinct, action)
			}
			sort.Strings(distinct)
			contradicts = append(contradicts, Contradiction{
				ID:      id,
				Actions: distinct,
				Reason:  "same record id carries incompatible actions in one batch",
			})
		}
	}
	sort.Slice(contradicts, func(i, j int) bool { return contradicts[i].ID < contradicts[j].ID })
	return itemErrors, contradicts
}

// ApplyBatch validates and applies a batch. On any malformed item or
// contradiction the whole batch is rejected and the store is left untouched.
func (s *Store) ApplyBatch(items []BatchItem) (BatchResult, map[int]string, []Contradiction) {
	itemErrors, contradicts := Validate(items)
	if len(itemErrors) > 0 || len(contradicts) > 0 {
		return BatchResult{}, itemErrors, contradicts
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	duplicates := 0
	result := BatchResult{Processed: []Record{}}
	seenInBatch := map[string]bool{}
	for _, item := range items {
		if seenInBatch[item.ID] {
			duplicates++
		}
		seenInBatch[item.ID] = true
		rec := Record{
			ID:        item.ID,
			Action:    item.Action,
			Duration:  item.Duration,
			Note:      item.Note,
			UpdatedAt: s.now().UTC(),
		}
		s.records[item.ID] = rec
		result.Processed = append(result.Processed, rec)
	}
	result.Duplicates = duplicates
	return result, nil, nil
}
