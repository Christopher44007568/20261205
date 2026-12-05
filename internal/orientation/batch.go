package orientation

import (
	"fmt"
	"time"
)

// RecordStatus is the lifecycle status of a current response record.
type RecordStatus string

const (
	RecordProcessed RecordStatus = "processed"
	RecordConfirmed RecordStatus = "confirmed"
	RecordBlocked   RecordStatus = "blocked-confirmed"
	RecordError     RecordStatus = "error"
)

// ResultRecord is one processed screen-orientation-response record.
type ResultRecord struct {
	ID           string       `json:"id"`
	BatchID      string       `json:"batchId,omitempty"`
	InputVersion string       `json:"inputVersion"`
	Observation  Observation  `json:"observation"`
	Response     *Response    `json:"response,omitempty"`
	Status       RecordStatus `json:"status"`
	Error        *FieldError  `json:"error,omitempty"`
	CreatedAt    time.Time    `json:"createdAt"`
	UpdatedAt    time.Time    `json:"updatedAt"`
}

// ArchiveEntry is an immutable snapshot of old results replaced by a batch run.
type ArchiveEntry struct {
	ID         string         `json:"id"`
	ArchivedAt time.Time      `json:"archivedAt"`
	Reason     string         `json:"reason"`
	BatchID    string         `json:"batchId,omitempty"`
	Records    []ResultRecord `json:"records"`
}

// DecisionRecord is a confirmed decision. It is frozen and never mutated by
// later batch processing.
type DecisionRecord struct {
	RecordID     string    `json:"recordId"`
	Decision     string    `json:"decision"`
	Note         string    `json:"note,omitempty"`
	InputVersion string    `json:"inputVersion"`
	Response     Response  `json:"response"`
	LogID        string    `json:"logId"`
	ConfirmedAt  time.Time `json:"confirmedAt"`
}

// BatchRecordInput is one record in a batch request.
type BatchRecordInput struct {
	RecordID    string      `json:"recordId"`
	Observation Observation `json:"observation"`
}

// BatchRequest processes multiple orientation-response records in one run.
type BatchRequest struct {
	BatchID string             `json:"batchId"`
	Records []BatchRecordInput `json:"records"`
}

// BatchItemResult is the per-record outcome.
type BatchItemResult struct {
	RecordID          string          `json:"recordId"`
	OK                bool            `json:"ok"`
	Blocked           bool            `json:"blocked,omitempty"`
	Record            *ResultRecord   `json:"record,omitempty"`
	Error             *FieldError     `json:"error,omitempty"`
	ConfirmedDecision *DecisionRecord `json:"confirmedDecision,omitempty"`
}

// BatchResponse is the batch run outcome including newly created archives.
type BatchResponse struct {
	BatchID      string            `json:"batchId"`
	InputVersion string            `json:"inputVersion"`
	Results      []BatchItemResult `json:"results"`
	Archived     []ArchiveEntry    `json:"archived"`
	ArchiveTotal int               `json:"archiveTotal"`
	GeneratedAt  time.Time         `json:"generatedAt"`
}

// Batch processes many records deterministically:
//   - old current results for reused record ids are snapshotted into an
//     archive entry before replacement ("旧结果归档");
//   - records with an already confirmed decision are never overwritten: the
//     new attempt is reported as blocked and the frozen decision is returned
//     ("后续变更不得推翻已确认决定");
//   - per-record validation errors are captured with their error location and
//     do not abort the rest of the batch.
func (c *Controller) Batch(req BatchRequest) (*BatchResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.batchSeq++
	batchID := req.BatchID
	if batchID == "" {
		batchID = fmt.Sprintf("batch-%d-%d", time.Now().UnixNano(), c.batchSeq)
	}
	inputVersion := InputVersionOf(req)
	now := time.Now().UTC()
	out := &BatchResponse{
		BatchID:      batchID,
		InputVersion: inputVersion,
		Results:      make([]BatchItemResult, 0, len(req.Records)),
		Archived:     []ArchiveEntry{},
		GeneratedAt:  now,
	}

	// Snapshot every old current result that this run will replace. Confirmed
	// records are not replaced (their decision is frozen separately).
	var superseded []ResultRecord
	replacedIDs := map[string]bool{}
	for _, in := range req.Records {
		rid := in.RecordID
		if rid == "" {
			rid = fmt.Sprintf("rec-batch-%d-%d", c.batchSeq, len(out.Results)+1)
		}
		if dec, confirmed := c.decisions[rid]; confirmed {
			_ = dec
			continue
		}
		if old, exists := c.records[rid]; exists && old.Status != RecordError {
			snapshot := *old
			superseded = append(superseded, snapshot)
			replacedIDs[rid] = true
		}
	}
	if len(superseded) > 0 {
		entry := ArchiveEntry{
			ID:         fmt.Sprintf("archive-%d-%d", time.Now().UnixNano(), c.batchSeq),
			ArchivedAt: now,
			Reason:     "batch-replace",
			BatchID:    batchID,
			Records:    superseded,
		}
		c.archive = append(c.archive, entry)
		out.Archived = append(out.Archived, entry)
		c.log.Append(LogEntry{
			Action:       "batch.archive",
			InputVersion: inputVersion,
			Status:       "archived",
			Detail: map[string]any{
				"batchId":     batchID,
				"archiveId":   entry.ID,
				"recordCount": len(superseded),
				"recordIds":   archiveRecordIDs(superseded),
			},
		})
	}

	errorCount, blockedCount, okCount := 0, 0, 0
	for _, in := range req.Records {
		rid := in.RecordID
		if rid == "" {
			rid = fmt.Sprintf("rec-batch-%d-%d", c.batchSeq, len(out.Results)+1)
		}
		iv := InputVersionOf(in.Observation)
		sampleID := in.Observation.SampleID
		sampleName := c.sampleNameLocked(sampleID)

		if dec, confirmed := c.decisions[rid]; confirmed {
			blockedCount++
			c.log.Append(LogEntry{
				Action:       "batch.blocked-confirmed",
				RecordID:     rid,
				SampleID:     sampleID,
				SampleName:   sampleName,
				InputVersion: iv,
				Status:       "blocked",
				Detail:       map[string]any{"batchId": batchID, "confirmedAt": dec.ConfirmedAt.Format(time.RFC3339)},
			})
			out.Results = append(out.Results, BatchItemResult{
				RecordID:          rid,
				OK:                true,
				Blocked:           true,
				ConfirmedDecision: dec,
			})
			continue
		}

		if err := ValidateObservation(in.Observation); err != nil {
			fe, ok := err.(*FieldError)
			if !ok {
				fe = NewFieldError("batch-validate", "observation", "INVALID_OBSERVATION", err.Error())
			}
			errorCount++
			c.log.Append(LogEntry{
				Action:        "batch.record-error",
				RecordID:      rid,
				SampleID:      sampleID,
				SampleName:    sampleName,
				InputVersion:  iv,
				Status:        "error",
				ErrorCode:     fe.Code,
				ErrorMessage:  fe.Message,
				ErrorStage:    fe.Stage,
				ErrorField:    fe.Field,
				ErrorLocation: fe.Location,
				Detail:        map[string]any{"batchId": batchID},
			})
			out.Results = append(out.Results, BatchItemResult{RecordID: rid, OK: false, Error: fe})
			continue
		}

		decision := Classify(in.Observation)
		resp := Response{
			RecordID:     rid,
			InputVersion: iv,
			Decision:     decision,
			Observation:  in.Observation,
			GeneratedAt:  now,
		}
		record := &ResultRecord{
			ID:           rid,
			BatchID:      batchID,
			InputVersion: iv,
			Observation:  in.Observation,
			Response:     &resp,
			Status:       RecordProcessed,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if old, exists := c.records[rid]; exists && replacedIDs[rid] {
			record.CreatedAt = old.CreatedAt
		}
		c.records[rid] = record
		okCount++
		c.log.Append(LogEntry{
			Action:       "batch.record",
			RecordID:     rid,
			SampleID:     sampleID,
			SampleName:   sampleName,
			InputVersion: iv,
			Status:       "ok",
			Detail: map[string]any{
				"batchId":    batchID,
				"direction":  string(decision.Direction),
				"source":     string(decision.Source),
				"superseded": replacedIDs[rid],
			},
		})
		out.Results = append(out.Results, BatchItemResult{RecordID: rid, OK: true, Record: record})
	}

	out.ArchiveTotal = len(c.archive)
	c.log.Append(LogEntry{
		Action:       "batch.process",
		InputVersion: inputVersion,
		Status:       "ok",
		Detail: map[string]any{
			"batchId":      batchID,
			"total":        len(req.Records),
			"processed":    okCount,
			"errors":       errorCount,
			"blocked":      blockedCount,
			"archivedRun":  len(out.Archived),
			"archiveTotal": len(c.archive),
		},
	})
	return out, nil
}

func archiveRecordIDs(records []ResultRecord) []string {
	ids := make([]string, 0, len(records))
	for _, r := range records {
		ids = append(ids, r.ID)
	}
	return ids
}

// Confirm freezes the current processed result as an immutable decision.
// Repeated confirmation is idempotent and returns the original decision.
func (c *Controller) Confirm(recordID, note string) (*DecisionRecord, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if dec, ok := c.decisions[recordID]; ok {
		return dec, nil
	}
	rec, ok := c.records[recordID]
	if !ok {
		return nil, NotFound("record", recordID)
	}
	if rec.Response == nil || rec.Status == RecordError {
		return nil, NewFieldError("confirm-decision", "recordId", "RECORD_NOT_CONFIRMABLE",
			"记录没有可确认的有效响应结果: "+recordID)
	}
	now := time.Now().UTC()
	dec := &DecisionRecord{
		RecordID:     recordID,
		Decision:     "confirmed",
		Note:         note,
		InputVersion: rec.InputVersion,
		Response:     *rec.Response,
		ConfirmedAt:  now,
	}
	entry := c.log.Append(LogEntry{
		Action:       "decision.confirm",
		RecordID:     recordID,
		SampleID:     rec.Observation.SampleID,
		SampleName:   c.sampleNameLocked(rec.Observation.SampleID),
		InputVersion: rec.InputVersion,
		Status:       "confirmed",
		Detail:       map[string]any{"note": note, "frozenDirection": string(dec.Response.Direction)},
	})
	dec.LogID = entry.ID
	c.decisions[recordID] = dec
	rec.Status = RecordConfirmed
	rec.UpdatedAt = now
	return dec, nil
}

// ListRecords returns current records in insertion-ish map order sorted by ID.
func (c *Controller) ListRecords() []ResultRecord {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]ResultRecord, 0, len(c.records))
	for _, r := range c.records {
		out = append(out, *r)
	}
	sortRecordsByID(out)
	return out
}

// ListArchive returns all archive entries oldest first.
func (c *Controller) ListArchive() []ArchiveEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]ArchiveEntry, len(c.archive))
	copy(out, c.archive)
	return out
}

// ListDecisions returns all confirmed decisions sorted by record id.
func (c *Controller) ListDecisions() []DecisionRecord {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]DecisionRecord, 0, len(c.decisions))
	for _, d := range c.decisions {
		out = append(out, *d)
	}
	sortDecisionsByID(out)
	return out
}

// ListLogs returns the append-only operation log.
func (c *Controller) ListLogs() []LogEntry { return c.log.All() }

// Reconstruct restores the input version and error location for a record from
// the operation log alone. It works even when the referenced source sample has
// been removed from the active catalog.
func (c *Controller) Reconstruct(recordID string) Reconstruction {
	c.mu.Lock()
	entries := c.log.ForRecord(recordID)
	c.mu.Unlock()

	recon := Reconstruction{
		RecordID:   recordID,
		Found:      len(entries) > 0,
		LogIDs:     make([]string, 0, len(entries)),
		Entries:    entries,
		RestoredAt: time.Now().UTC(),
	}
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		recon.LogIDs = append(recon.LogIDs, e.ID)
		if recon.InputVersion == "" && e.InputVersion != "" {
			recon.InputVersion = e.InputVersion
		}
		if recon.SourceSampleID == "" && e.SampleID != "" {
			recon.SourceSampleID = e.SampleID
			recon.SourceName = e.SampleName
		}
		if e.Status == "error" && recon.ErrorLocation == "" {
			recon.ErrorCode = e.ErrorCode
			recon.ErrorMessage = e.ErrorMessage
			recon.ErrorStage = e.ErrorStage
			recon.ErrorField = e.ErrorField
			recon.ErrorLocation = e.ErrorLocation
		}
	}
	if recon.SourceSampleID != "" {
		recon.SourceExists = c.SampleExists(recon.SourceSampleID)
		if recon.SourceName == "" {
			if s, err := c.GetSample(recon.SourceSampleID); err == nil {
				recon.SourceName = s.Name
			}
		}
	}
	return recon
}

// Reset restores the seeded catalog and clears records, archive, decisions and
// the log. It makes the whole workflow repeatable for verification.
func (c *Controller) Reset() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	samples := MustLoadSamples()
	c.samples = make(map[string]Sample, len(samples))
	c.sampleOrder = nil
	for _, s := range samples {
		c.samples[s.ID] = s
		c.sampleOrder = append(c.sampleOrder, s.ID)
	}
	c.records = make(map[string]*ResultRecord)
	c.decisions = make(map[string]*DecisionRecord)
	c.archive = nil
	c.batchSeq = 0
	if err := c.log.Reset(); err != nil {
		return err
	}
	c.log.Append(LogEntry{
		Action: "system.reset",
		Status: "ok",
		Detail: map[string]any{"samples": len(samples), "note": "state restored to controlled seed"},
	})
	return nil
}
