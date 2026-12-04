package convert

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"i18nconv/internal/checkpoint"
	"i18nconv/internal/formats"
	"i18nconv/internal/model"
)

func richResource() *model.Resource {
	return &model.Resource{Format: formats.PO, Entries: []model.Entry{
		{
			ID: "hello", Context: "home", Singular: "你好",
			Comments: []string{"translator note"}, Extracted: []string{"from template"},
			References: []string{"src/home.go:12"}, Flags: []string{"fuzzy"},
		},
		{ID: "item", PluralID: "items", Singular: "个", Plurals: map[int]string{1: "复"}},
	}}
}

func TestPlanLossToJSON(t *testing.T) {
	loss := PlanLoss(richResource(), formats.JSON)
	if loss.Empty() {
		t.Fatal("expected loss for po -> json")
	}
	fields := map[string]bool{}
	for _, item := range loss.Items {
		fields[item.Field] = true
	}
	for _, want := range []string{model.FieldTranslatorComment, model.FieldExtractedComment, model.FieldReference, model.FieldFlag} {
		if !fields[want] {
			t.Fatalf("expected loss item for %s, got %+v", want, loss.Items)
		}
	}
	if fields[model.FieldContext] || fields[model.FieldPlural] {
		t.Fatal("context and plural must not be reported as loss for json")
	}
}

func TestPlanLossToPOIsLossless(t *testing.T) {
	if loss := PlanLoss(richResource(), formats.PO); !loss.Empty() {
		t.Fatalf("po target must be lossless, got %+v", loss.Items)
	}
}

func TestRoundTripThroughCSV(t *testing.T) {
	report, err := RoundTrip(richResource(), formats.CSV)
	if err != nil {
		t.Fatal(err)
	}
	if !report.ExpressibleOK {
		t.Fatalf("expressible fields must survive csv round-trip: %+v", report.FieldDiffs)
	}
	if report.Loss.Empty() {
		t.Fatal("expected explicit loss report for extracted comments/refs/flags")
	}
}

func TestRoundTripThroughPO(t *testing.T) {
	report, err := RoundTrip(richResource(), formats.PO)
	if err != nil {
		t.Fatal(err)
	}
	if !report.ExpressibleOK || !report.Loss.Empty() {
		t.Fatalf("po round-trip must be fully lossless: %+v", report)
	}
}

func TestJobConfirmCancelAndNoOverwrite(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(nil)
	content := []byte("msgid \"a\"\nmsgstr \"甲\"\n")
	plan := func(out string) *Job {
		job, _, err := mgr.Plan(PlanRequest{
			SourceFormat: "po", TargetFormat: "json",
			SourceName: "in.po", Content: content, OutputPath: out,
		})
		if err != nil {
			t.Fatal(err)
		}
		return job
	}

	// Cancel writes nothing.
	out1 := filepath.Join(dir, "cancelled.json")
	job := plan(out1)
	if err := mgr.Cancel(job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out1); !os.IsNotExist(err) {
		t.Fatal("cancelled job must not write output")
	}

	// Confirm writes exactly once; a second confirm of the same job fails.
	out2 := filepath.Join(dir, "ok.json")
	job = plan(out2)
	if _, err := mgr.Confirm(job.ID, content); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Confirm(job.ID, content); !errors.Is(err, ErrUnknownJob) {
		t.Fatal("job must be consumed after confirm")
	}

	// Existing files are never overwritten.
	job = plan(out2)
	if _, err := mgr.Confirm(job.ID, content); !errors.Is(err, ErrExists) {
		t.Fatalf("expected ErrExists, got %v", err)
	}
}

func TestIdempotentPlan(t *testing.T) {
	mgr := NewManager(nil)
	req := PlanRequest{
		SourceFormat: "po", TargetFormat: "csv",
		SourceName: "in.po", Content: []byte("msgid \"a\"\nmsgstr \"甲\"\n"),
		OutputPath: "out.csv", IdempotencyKey: "key-1",
	}
	job1, created1, err := mgr.Plan(req)
	if err != nil || !created1 {
		t.Fatalf("first plan: created=%v err=%v", created1, err)
	}
	job2, created2, err := mgr.Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	if created2 || job1.ID != job2.ID {
		t.Fatal("retry with same idempotency key must return the same job")
	}
}

func TestCheckpointConflict(t *testing.T) {
	store, err := checkpoint.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("msgid \"a\"\nmsgstr \"甲\"\n")
	cp := checkpoint.Checkpoint{
		Action: "convert:po->csv", InputPath: "in.po",
		InputHash: checkpoint.HashContent(content),
	}
	if err := store.Record(cp); err != nil {
		t.Fatal(err)
	}
	got, conflict, err := store.Verify("convert:po->csv", "in.po", content)
	if err != nil || conflict != nil || got == nil {
		t.Fatalf("same-version verify: cp=%v conflict=%v err=%v", got, conflict, err)
	}

	// Simulate an old-version checkpoint by rewriting the file.
	path := store.Path("convert:po->csv", "in.po")
	if err := os.WriteFile(path, []byte(`{"version":"0","action":"convert:po->csv","input_path":"in.po","input_hash":"`+cp.InputHash+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, conflict, err = store.Verify("convert:po->csv", "in.po", content)
	if err != nil {
		t.Fatal(err)
	}
	if conflict == nil || conflict.StoredVersion != "0" || conflict.CurrentVersion != checkpoint.Version {
		t.Fatalf("expected version conflict, got %+v", conflict)
	}
	if conflict.InputChanged {
		t.Fatal("input is unchanged; InputChanged must be false")
	}
}
