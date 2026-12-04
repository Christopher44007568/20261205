package store

import "sort"

// UpsertMeasurement stores a detection result keyed by resource/strategy/region.
// Re-detecting the same triple overwrites its record rather than stacking
// duplicate timings; the original history stays available via step traces.
func (s *Store) UpsertMeasurement(m Measurement) (Measurement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m.UpdatedAt == "" {
		m.UpdatedAt = nowISO()
	}
	for i := range s.data.Measurements {
		cur := &s.data.Measurements[i]
		if cur.ResourceID == m.ResourceID && cur.Strategy == m.Strategy && cur.RegionID == m.RegionID {
			m.ID = cur.ID
			*cur = m
			return m, s.flushLocked()
		}
	}
	if m.ID == "" {
		m.ID = m.ResourceID + "-" + m.Strategy + "-" + m.RegionID
	}
	s.data.Measurements = append(s.data.Measurements, m)
	sort.Slice(s.data.Measurements, func(i, j int) bool {
		return s.data.Measurements[i].ID < s.data.Measurements[j].ID
	})
	return m, s.flushLocked()
}

// ListMeasurements returns all measurements, including those whose font was
// deleted, optionally filtered by resource.
func (s *Store) ListMeasurements(resourceID string) []Measurement {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Measurement, 0, len(s.data.Measurements))
	for _, m := range s.data.Measurements {
		if resourceID != "" && m.ResourceID != resourceID {
			continue
		}
		out = append(out, m)
	}
	return out
}

// UnconfirmedKeys returns resource/strategy/region triples still pending so a
// strategy switch only recomputes results the user has not confirmed.
func (s *Store) UnconfirmedKeys(strategy, regionID string) map[string]struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]struct{}{}
	for _, m := range s.data.Measurements {
		if m.Confirmed {
			continue
		}
		if strategy != "" && m.Strategy != strategy {
			continue
		}
		if regionID != "" && m.RegionID != regionID {
			continue
		}
		out[m.ResourceID+"|"+m.Strategy+"|"+m.RegionID] = struct{}{}
	}
	return out
}

// Confirm marks a measurement as user-verified; confirmed records are skipped
// by every subsequent recomputation.
func (s *Store) Confirm(id string) (Measurement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Measurements {
		if s.data.Measurements[i].ID == id {
			s.data.Measurements[i].Confirmed = true
			s.data.Measurements[i].UpdatedAt = nowISO()
			err := s.flushLocked()
			return s.data.Measurements[i], err
		}
	}
	return Measurement{}, ErrNotFound
}

// AppendStep records a run step. It is idempotent on (runId, stepKey): a
// retried run cannot execute or append the same step twice.
func (s *Store) AppendStep(rec StepRecord) (StepRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Steps {
		if s.data.Steps[i].RunID == rec.RunID && s.data.Steps[i].StepKey == rec.StepKey {
			return s.data.Steps[i], true, nil
		}
	}
	if rec.StartedAt == "" {
		rec.StartedAt = nowISO()
	}
	if rec.EndedAt == "" {
		rec.EndedAt = nowISO()
	}
	s.data.Steps = append(s.data.Steps, rec)
	return rec, false, s.flushLocked()
}

// ListSteps returns the trace for a run (or all runs when runID is empty).
func (s *Store) ListSteps(runID string) []StepRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]StepRecord, 0, len(s.data.Steps))
	for _, rec := range s.data.Steps {
		if runID != "" && rec.RunID != runID {
			continue
		}
		out = append(out, rec)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].RunID != out[j].RunID {
			return out[i].RunID < out[j].RunID
		}
		return out[i].StepKey < out[j].StepKey
	})
	return out
}

// StepExists reports whether a step already ran, enabling no-op retries.
func (s *Store) StepExists(runID, stepKey string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, rec := range s.data.Steps {
		if rec.RunID == runID && rec.StepKey == stepKey {
			return true
		}
	}
	return false
}

// Snapshot returns an independent copy of all stored data (used by tests).
func (s *Store) Snapshot() fileData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	dup := fileData{
		Resources:    append([]FontResource(nil), s.data.Resources...),
		Measurements: append([]Measurement(nil), s.data.Measurements...),
		Steps:        append([]StepRecord(nil), s.data.Steps...),
	}
	return dup
}
