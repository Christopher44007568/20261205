package treetbl

import "time"

// AuditEntry is one call record. Entries are append-only and returned in the
// exact order calls arrived, giving a checkable trail of every operation.
type AuditEntry struct {
	Seq       int       `json:"seq"`
	Time      time.Time `json:"time"`
	Method    string    `json:"method"`
	Path      string    `json:"path"`
	Action    string    `json:"action"`
	OK        bool      `json:"ok"`
	Status    int       `json:"status"`
	Version   int       `json:"version"`
	Detail    string    `json:"detail,omitempty"`
	ClientReq string    `json:"clientRequestId,omitempty"`
}

// Audit returns a copy of the call log in arrival order. Callers that may
// run concurrently must hold at least the read lock.
func (s *Store) Audit() []AuditEntry {
	out := make([]AuditEntry, len(s.audit))
	copy(out, s.audit)
	return out
}

// Record appends one entry while the caller holds the write lock. Failures
// are recorded too, so a dropped call can never silently disappear.
func (s *Store) Record(e AuditEntry) AuditEntry {
	e.Seq = len(s.audit) + 1
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	e.Version = s.Version
	s.audit = append(s.audit, e)
	return e
}
