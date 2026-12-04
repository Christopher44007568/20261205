package session

import (
	"fmt"

	"multilang-compare/internal/compare"
)

// CheckpointSummary is the lightweight view returned in list responses.
type CheckpointSummary struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Version    int    `json:"version"`
	BaseLocale string `json:"baseLocale"`
	CreatedAt  string `json:"createdAt"`
	Note       string `json:"note,omitempty"`
}

// CreateCheckpoint snapshots the whole flow state. The snapshot is immutable:
// later patches, base switches and visibility changes never mutate it.
func (s *Session) CreateCheckpoint(label, note, source string) CheckpointSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := Checkpoint{
		ID:            newID("cp"),
		Label:         label,
		Version:       s.state.Version,
		BaseLocale:    s.state.BaseLocale,
		Locales:       cloneBundles(s.state.Locales),
		Terms:         cloneTerms(s.state.Terms),
		HiddenLocales: append([]string(nil), s.state.HiddenLocales...),
		Directions:    cloneDirections(s.state.Directions),
		CreatedAt:     nowUTC(),
		Note:          note,
	}
	s.state.Checkpoints = append(s.state.Checkpoints, cp)
	s.state.History = append(s.state.History,
		fmt.Sprintf("%s checkpoint source=%s id=%s label=%q version=%d",
			nowUTC(), source, cp.ID, label, s.state.Version))
	return CheckpointSummary{
		ID: cp.ID, Label: cp.Label, Version: cp.Version,
		BaseLocale: cp.BaseLocale, CreatedAt: cp.CreatedAt, Note: cp.Note,
	}
}

// ListCheckpoints returns all stored checkpoints, oldest first.
func (s *Session) ListCheckpoints() []CheckpointSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]CheckpointSummary, 0, len(s.state.Checkpoints))
	for _, cp := range s.state.Checkpoints {
		out = append(out, CheckpointSummary{
			ID: cp.ID, Label: cp.Label, Version: cp.Version,
			BaseLocale: cp.BaseLocale, CreatedAt: cp.CreatedAt, Note: cp.Note,
		})
	}
	return out
}

// Restore returns the flow to an old checkpoint, then re-runs the compare.
// The fresh response keeps per-key provenance marked "restore", so each diff
// can still be traced back to its source entry and resource key.
func (s *Session) Restore(checkpointID, source string) (compare.Response, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var snapshot *Checkpoint
	for i := range s.state.Checkpoints {
		if s.state.Checkpoints[i].ID == checkpointID {
			snapshot = &s.state.Checkpoints[i]
		}
	}
	if snapshot == nil {
		return compare.Response{}, "", fmt.Errorf("checkpoint %q not found", checkpointID)
	}

	s.state.BaseLocale = snapshot.BaseLocale
	s.state.Locales = cloneBundles(snapshot.Locales)
	s.state.Terms = cloneTerms(snapshot.Terms)
	s.state.HiddenLocales = append([]string(nil), snapshot.HiddenLocales...)
	s.state.Directions = cloneDirections(snapshot.Directions)
	s.state.Version++
	s.state.UpdatedAt = nowUTC()

	origins := map[originTarget]string{}
	for _, bundle := range snapshot.Locales {
		for key := range bundle.Items {
			// Wildcard locale: restore is a full-snapshot operation, so even
			// missing-key diffs (absent from one bundle) trace back to it.
			origins[originTarget{key: key}] = "restore"
		}
	}
	entryID := newID("cmp")
	resp, err := s.rerun(entryID, source, origins)
	if err != nil {
		return compare.Response{}, entryID, err
	}
	s.state.History = append(s.state.History,
		fmt.Sprintf("%s restore source=%s checkpoint=%s version=%d",
			nowUTC(), source, checkpointID, s.state.Version))
	return resp, entryID, nil
}

// Snapshot returns the non-compare parts of current state for status calls.
func (s *Session) Snapshot() (State, []FailedBranch, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	failed := append([]FailedBranch(nil), s.state.FailedBranches...)
	history := append([]string(nil), s.state.History...)
	state := s.state
	state.Locales = cloneBundles(s.state.Locales)
	state.Terms = cloneTerms(s.state.Terms)
	state.Directions = cloneDirections(s.state.Directions)
	state.HiddenLocales = append([]string(nil), s.state.HiddenLocales...)
	return state, failed, history
}

func cloneDirections(in map[string]Direction) map[string]Direction {
	out := make(map[string]Direction, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}
