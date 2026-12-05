package inherit

import "time"

// LiveReport builds the current report from the on-disk local state without
// creating a task or mutating anything.
func (s *Store) LiveReport() *Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buildLiveReportLocked(nil, nil, nil)
}

// MigrationPlan returns the item-by-item classification of the pending legacy
// batch.
func (s *Store) MigrationPlan() *MigrationResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return PlanMigration(append([]LegacySetting(nil), s.legacy.Records...), time.Now())
}
