package orientation_test

import (
	"errors"
	"strings"
	"testing"

	"orientation-demo/internal/orientation"
)

func newTestController(t *testing.T) *orientation.Controller {
	t.Helper()
	controller, err := orientation.NewController("")
	if err != nil {
		t.Fatalf("NewController: %v", err)
	}
	t.Cleanup(func() { _ = controller.Close() })
	return controller
}

func TestEvaluateWritesInputVersionLog(t *testing.T) {
	controller := newTestController(t)
	samples := orientation.MustLoadSamples()
	portrait := sampleByID(t, samples, "sample-portrait-api")

	result, err := controller.Evaluate(orientation.EvaluateRequest{
		RecordID:    "rec-eval-ok",
		Observation: portrait.Observation,
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if result.Response.RecordID != "rec-eval-ok" {
		t.Errorf("recordId = %q", result.Response.RecordID)
	}
	if result.Response.Direction != orientation.DirectionPortrait {
		t.Errorf("direction = %q", result.Response.Direction)
	}
	if result.Response.InputVersion != portrait.InputVersion {
		t.Errorf("input version %s != sample version %s", result.Response.InputVersion, portrait.InputVersion)
	}
	if result.LogID == "" {
		t.Error("log id should be returned")
	}
	entries := controller.Log().ForRecord("rec-eval-ok")
	if len(entries) != 1 || entries[0].Status != "ok" || entries[0].InputVersion == "" {
		t.Fatalf("expected one ok log entry with input version, got %+v", entries)
	}
}

// TestReconstructAfterSourceRemoval is the core provenance requirement:
// after the source sample object is deleted, the operation log must still
// restore the input version and the error location.
func TestReconstructAfterSourceRemoval(t *testing.T) {
	controller := newTestController(t)
	const recordID = "rec-r8-provenance"

	_, err := controller.Evaluate(orientation.EvaluateRequest{
		RecordID: recordID,
		Observation: orientation.Observation{
			SampleID:     "sample-removal-probe",
			APISupported: true,
			Orientation:  orientation.OrientationState{Type: "portrait-primary", Angle: 0},
			Viewport:     orientation.Viewport{Width: 0, Height: 844},
		},
	})
	var fieldErr *orientation.FieldError
	if !errors.As(err, &fieldErr) {
		t.Fatalf("expected *FieldError, got %T: %v", err, err)
	}
	if fieldErr.Code != "INVALID_VIEWPORT" || !strings.Contains(fieldErr.Location, "classify.go") {
		t.Fatalf("unexpected field error: %+v", fieldErr)
	}

	if !controller.SampleExists("sample-removal-probe") {
		t.Fatal("probe sample should exist before removal")
	}
	if _, err := controller.RemoveSample("sample-removal-probe"); err != nil {
		t.Fatalf("RemoveSample: %v", err)
	}
	if controller.SampleExists("sample-removal-probe") {
		t.Fatal("probe sample should be removed")
	}
	if _, err := controller.GetSample("sample-removal-probe"); !orientation.IsNotFound(err) {
		t.Fatalf("GetSample after removal should be NotFound, got %v", err)
	}

	recon := controller.Reconstruct(recordID)
	if !recon.Found {
		t.Fatal("reconstruction should find log entries for the record")
	}
	if !strings.HasPrefix(recon.InputVersion, "sha256:") || len(recon.InputVersion) != 71 {
		t.Errorf("restored input version invalid: %q", recon.InputVersion)
	}
	if recon.ErrorLocation == "" || !strings.Contains(recon.ErrorLocation, "classify.go") {
		t.Errorf("restored error location missing: %q", recon.ErrorLocation)
	}
	if recon.ErrorCode != "INVALID_VIEWPORT" || recon.ErrorField != "viewport.width/height" {
		t.Errorf("restored error identity wrong: code=%q field=%q", recon.ErrorCode, recon.ErrorField)
	}
	if recon.SourceSampleID != "sample-removal-probe" {
		t.Errorf("sourceSampleId = %q", recon.SourceSampleID)
	}
	if recon.SourceExists {
		t.Error("sourceExists should be false after removal")
	}
	if len(recon.LogIDs) < 1 {
		t.Errorf("expected at least one linked log id, got %d", len(recon.LogIDs))
	}

	missing := controller.Reconstruct("rec-does-not-exist")
	if missing.Found || missing.InputVersion != "" || missing.ErrorLocation != "" {
		t.Errorf("unknown record reconstruction should be empty, got %+v", missing)
	}
}

func TestBatchArchiveAndConfirmedDecisionImmutability(t *testing.T) {
	controller := newTestController(t)
	samples := orientation.MustLoadSamples()
	portrait := sampleByID(t, samples, "sample-portrait-api")
	landscape := sampleByID(t, samples, "sample-landscape-api")
	locked := sampleByID(t, samples, "sample-rotation-locked")
	unsupported := sampleByID(t, samples, "sample-api-unsupported-landscape")

	batch1 := orientation.BatchRequest{
		BatchID: "batch-1",
		Records: []orientation.BatchRecordInput{
			{RecordID: "rec-keep", Observation: portrait.Observation},
			{RecordID: "rec-change", Observation: landscape.Observation},
			{RecordID: "rec-locked", Observation: locked.Observation},
			{RecordID: "rec-unsup", Observation: unsupported.Observation},
		},
	}
	resp1, err := controller.Batch(batch1)
	if err != nil {
		t.Fatalf("Batch 1: %v", err)
	}
	if len(resp1.Results) != 4 {
		t.Fatalf("batch results = %d, want 4", len(resp1.Results))
	}
	for _, item := range resp1.Results {
		if !item.OK || item.Record == nil || item.Record.Status != orientation.RecordProcessed {
			t.Errorf("item %s not processed: %+v", item.RecordID, item)
		}
	}
	if len(resp1.Archived) != 0 || resp1.ArchiveTotal != 0 {
		t.Fatalf("first batch should not archive anything, got %+v", resp1.Archived)
	}

	decision, err := controller.Confirm("rec-keep", "确认竖屏布局")
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	if decision.Decision != "confirmed" || decision.Response.Direction != orientation.DirectionPortrait {
		t.Fatalf("unexpected decision: %+v", decision)
	}
	originalVersion := decision.InputVersion
	originalConfirmedAt := decision.ConfirmedAt

	// Idempotent confirm returns the frozen decision.
	again, err := controller.Confirm("rec-keep", "重复确认")
	if err != nil {
		t.Fatalf("Confirm idempotent: %v", err)
	}
	if !again.ConfirmedAt.Equal(originalConfirmedAt) || again.InputVersion != originalVersion {
		t.Error("repeat confirm must return the original frozen decision")
	}

	// Second batch changes rec-keep (must be blocked) and rec-change (old
	// result must be archived before replacement).
	changedPortrait := portrait.Observation
	changedPortrait.Viewport = orientation.Viewport{Width: 320, Height: 568}
	batch2 := orientation.BatchRequest{
		BatchID: "batch-2",
		Records: []orientation.BatchRecordInput{
			{RecordID: "rec-keep", Observation: changedPortrait},
			{RecordID: "rec-change", Observation: portrait.Observation},
			{RecordID: "rec-locked", Observation: locked.Observation},
			{RecordID: "rec-unsup", Observation: unsupported.Observation},
		},
	}
	resp2, err := controller.Batch(batch2)
	if err != nil {
		t.Fatalf("Batch 2: %v", err)
	}

	var blockedItem *orientation.BatchItemResult
	for i := range resp2.Results {
		item := &resp2.Results[i]
		if item.RecordID == "rec-keep" {
			blockedItem = item
		}
	}
	if blockedItem == nil || !blockedItem.Blocked || blockedItem.ConfirmedDecision == nil {
		t.Fatalf("rec-keep should be blocked by confirmed decision: %+v", resp2.Results)
	}
	if blockedItem.ConfirmedDecision.InputVersion != originalVersion {
		t.Error("confirmed decision input version was overturned by later batch")
	}

	if len(resp2.Archived) != 1 {
		t.Fatalf("second batch should create one archive entry, got %d", len(resp2.Archived))
	}
	archive := resp2.Archived[0]
	if archive.Reason != "batch-replace" || archive.BatchID != "batch-2" {
		t.Errorf("archive metadata wrong: %+v", archive)
	}
	archivedIDs := map[string]bool{}
	var archivedChange *orientation.ResultRecord
	for i := range archive.Records {
		record := &archive.Records[i]
		archivedIDs[record.ID] = true
		if record.ID == "rec-change" {
			archivedChange = record
		}
	}
	if !archivedIDs["rec-change"] || !archivedIDs["rec-locked"] || !archivedIDs["rec-unsup"] {
		t.Errorf("archive should contain the 3 replaced non-confirmed records, got %v", archivedIDs)
	}
	if archivedIDs["rec-keep"] {
		t.Error("confirmed record must not be archived/replaced as an old result")
	}
	if archivedChange == nil || archivedChange.Response == nil ||
		archivedChange.Response.Direction != orientation.DirectionLandscape {
		t.Fatalf("archived rec-change must preserve the OLD landscape result: %+v", archivedChange)
	}

	// Current record for rec-change now reflects the new portrait input.
	current := controller.ListRecords()
	var currentChange *orientation.ResultRecord
	for i := range current {
		if current[i].ID == "rec-change" {
			currentChange = &current[i]
		}
	}
	if currentChange == nil || currentChange.Response.Direction != orientation.DirectionPortrait {
		t.Fatalf("current rec-change should be the new portrait result, got %+v", currentChange)
	}

	// The confirmed decision store still has exactly one frozen decision.
	decisions := controller.ListDecisions()
	if len(decisions) != 1 || decisions[0].RecordID != "rec-keep" ||
		decisions[0].InputVersion != originalVersion {
		t.Fatalf("confirmed decisions must remain immutable: %+v", decisions)
	}

	actions := map[string]bool{}
	for _, entry := range controller.ListLogs() {
		actions[entry.Action] = true
	}
	if !actions["batch.archive"] || !actions["batch.blocked-confirmed"] || !actions["decision.confirm"] {
		t.Errorf("audit log missing expected actions: %v", actions)
	}
}

func TestBatchContinuesAfterRecordError(t *testing.T) {
	controller := newTestController(t)
	resp, err := controller.Batch(orientation.BatchRequest{
		Records: []orientation.BatchRecordInput{
			{RecordID: "rec-good", Observation: orientation.Observation{
				Viewport: orientation.Viewport{Width: 390, Height: 844}, APISupported: false, SizeChanged: true,
			}},
			{RecordID: "rec-bad", Observation: orientation.Observation{
				Viewport: orientation.Viewport{Width: -1, Height: 844},
			}},
		},
	})
	if err != nil {
		t.Fatalf("Batch should not fail as a whole: %v", err)
	}
	if len(resp.Results) != 2 {
		t.Fatalf("results = %d", len(resp.Results))
	}
	if resp.Results[0].OK != true || resp.Results[1].OK != false {
		t.Fatalf("unexpected per-record outcomes: %+v", resp.Results)
	}
	if resp.Results[1].Error == nil || resp.Results[1].Error.Location == "" {
		t.Fatalf("error record must carry location: %+v", resp.Results[1].Error)
	}
}

func TestResetRestoresSeedState(t *testing.T) {
	controller := newTestController(t)
	if _, err := controller.Evaluate(orientation.EvaluateRequest{
		RecordID:    "rec-temp",
		Observation: orientation.Observation{Viewport: orientation.Viewport{Width: 1, Height: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := controller.Batch(orientation.BatchRequest{Records: []orientation.BatchRecordInput{
		{RecordID: "rec-temp-batch", Observation: orientation.Observation{Viewport: orientation.Viewport{Width: 1, Height: 1}}},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := controller.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if len(controller.ListSamples()) != 8 {
		t.Errorf("after reset samples = %d, want 8", len(controller.ListSamples()))
	}
	if len(controller.ListRecords()) != 0 || len(controller.ListArchive()) != 0 || len(controller.ListDecisions()) != 0 {
		t.Error("after reset records/archive/decisions must be empty")
	}
	logs := controller.ListLogs()
	if len(logs) != 1 || logs[0].Action != "system.reset" {
		t.Errorf("after reset log should contain only system.reset, got %+v", logs)
	}
}

func TestOperationLogPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	first, err := orientation.NewController(dir)
	if err != nil {
		t.Fatalf("NewController first: %v", err)
	}
	if _, err := first.Evaluate(orientation.EvaluateRequest{
		RecordID: "rec-persist",
		Observation: orientation.Observation{
			APISupported: true,
			Orientation:  orientation.OrientationState{Type: "portrait-primary"},
			Viewport:     orientation.Viewport{Width: 390, Height: 844},
		},
	}); err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("Close first: %v", err)
	}

	second, err := orientation.NewController(dir)
	if err != nil {
		t.Fatalf("NewController second: %v", err)
	}
	defer second.Close()
	entries := second.Log().ForRecord("rec-persist")
	if len(entries) != 1 || entries[0].InputVersion == "" {
		t.Fatalf("persisted log should reload rec-persist entry: %+v", entries)
	}
}
