package langpack

import (
	"sort"
	"sync"
)

// LocalEdit is one piece of newer, not-yet-merged local content (for example
// an offline translation fix or a user override). Revision orders content:
// larger means newer.
type LocalEdit struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	Revision  int64  `json:"revision"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	Origin    string `json:"origin,omitempty"`
}

// UnmergedStore holds local edits scoped by lang/module. It is never cleared
// by a fallback or a successful retry: recovery merge must protect the newer
// content until the user explicitly discards or merges it.
type UnmergedStore struct {
	mu      sync.Mutex
	edits   map[string][]LocalEdit
	nextRev int64
}

// NewUnmergedStore creates an empty store whose auto revisions start above
// shipped pack revisions.
func NewUnmergedStore() *UnmergedStore {
	return &UnmergedStore{edits: make(map[string][]LocalEdit), nextRev: 100}
}

func editScope(lang, moduleID string) string { return lang + "\x00" + moduleID }

// Add appends an edit with an automatically assigned, monotonically increasing
// revision and returns the stored edit.
func (s *UnmergedStore) Add(lang, moduleID, key, value, origin string) LocalEdit {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextRev++
	edit := LocalEdit{Key: key, Value: value, Revision: s.nextRev, Origin: origin}
	scope := editScope(lang, moduleID)
	s.edits[scope] = append(s.edits[scope], edit)
	return edit
}

// AddEdit stores an explicit-revision edit (used by tests and replay).
func (s *UnmergedStore) AddEdit(lang, moduleID string, edit LocalEdit) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if edit.Revision > s.nextRev {
		s.nextRev = edit.Revision
	}
	scope := editScope(lang, moduleID)
	s.edits[scope] = append(s.edits[scope], edit)
}

// For returns the edits for one lang/module sorted by revision ascending.
func (s *UnmergedStore) For(lang, moduleID string) []LocalEdit {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.edits[editScope(lang, moduleID)]
	out := make([]LocalEdit, len(src))
	copy(out, src)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Revision < out[j].Revision })
	return out
}

// All returns every stored edit with its scope, for diagnostics.
func (s *UnmergedStore) All() map[string][]LocalEdit {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string][]LocalEdit, len(s.edits))
	for k, v := range s.edits {
		cp := make([]LocalEdit, len(v))
		copy(cp, v)
		out[k] = cp
	}
	return out
}

// Clear removes all unmerged content (explicit user action only).
func (s *UnmergedStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.edits = make(map[string][]LocalEdit)
}

// MergeResult is the outcome of a protected merge.
type MergeResult struct {
	Strings    map[string]string
	Protected  []string // keys won by a newer unmerged edit
	Superseded []string // edits older than the winning upstream revision
}

// MergeProtected builds the effective strings for a module recovery path.
//
// Ordering rules (revision = content freshness):
//  1. Start from the local fallback baseline (baseRev).
//  2. Apply the verified remote/incoming pack when its revision is at least
//     the current winner revision.
//  3. Apply unmerged edits in ascending revision order only when the edit is
//     strictly newer than the current winner for that key. A newer unmerged
//     edit is protected: neither older fallback nor older server content can
//     overwrite it. Older edits are recorded as superseded but retained in the
//     store by the caller.
func MergeProtected(base map[string]string, baseRev int64, incoming map[string]string, incomingRev int64, edits []LocalEdit) MergeResult {
	merged := make(map[string]string, len(base)+len(incoming))
	winnerRev := make(map[string]int64)
	for k, v := range base {
		merged[k] = v
		winnerRev[k] = baseRev
	}
	if incoming != nil {
		for k, v := range incoming {
			if incomingRev >= winnerRev[k] {
				merged[k] = v
				winnerRev[k] = incomingRev
			}
		}
	}
	res := MergeResult{Strings: merged}
	protectedSet := make(map[string]struct{})
	for _, edit := range edits {
		if edit.Revision > winnerRev[edit.Key] {
			merged[edit.Key] = edit.Value
			winnerRev[edit.Key] = edit.Revision
			protectedSet[edit.Key] = struct{}{}
		} else {
			res.Superseded = append(res.Superseded, edit.Key)
		}
	}
	for k := range protectedSet {
		res.Protected = append(res.Protected, k)
	}
	sort.Strings(res.Protected)
	sort.Strings(res.Superseded)
	return res
}
