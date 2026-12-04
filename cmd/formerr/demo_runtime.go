package main

import (
	"errors"
	"fmt"

	"formerr/internal/formerr"
	"formerr/internal/i18n"
)

// 5. Deleting a source object incrementally recomputes only affected regions.
func demoIncrementalDelete(c *demoChecker) {
	c.section("5. 删除来源对象后增量更新只重算受影响区域")
	ip := formerr.NewIncrementalPresenter(formerr.NewPresenter(), "zh-CN")
	sources := []formerr.Source{
		{ID: "src-validation", Name: "validation rules"},
		{ID: "src-profile", Name: "profile service"},
	}
	records := []formerr.ErrorRecord{
		{ID: "e-email-1", Field: "email", Code: "validation.email", Severity: formerr.SeverityError, SourceID: "src-validation"},
		{ID: "e-email-2", Field: "email", Code: "validation.pattern", Params: i18n.Params{"pattern": "^[a-z]+@example.com$"}, Severity: formerr.SeverityWarning, SourceID: "src-profile"},
		{ID: "e-name", Field: "name", Code: "validation.required", Severity: formerr.SeverityWarning, SourceID: "src-profile"},
	}
	if _, err := ip.Sync("zh-CN", sources, records); err != nil {
		c.check(false, "sync", err.Error())
		return
	}
	delta, err := ip.DeleteSource("src-validation")
	if err != nil {
		c.check(false, "delete source", err.Error())
		return
	}
	recomputed := map[formerr.RegionKey]bool{}
	for _, region := range delta.RecomputedRegions {
		recomputed[region] = true
	}
	cached := map[formerr.RegionKey]bool{}
	for _, region := range delta.CachedRegions {
		cached[region] = true
	}
	c.check(len(delta.AffectedFields) == 1 && delta.AffectedFields[0] == "email",
		"affected fields = [email]", delta.AffectedFields)
	c.check(recomputed[formerr.FieldRegion("email")] && recomputed[formerr.RegionSummary] && recomputed[formerr.RegionFocus],
		"email/summary/focus recomputed", delta.RecomputedRegions)
	c.check(cached[formerr.FieldRegion("name")], "unrelated name region served from cache", delta.CachedRegions)
	c.check(ip.RegionCallCount(formerr.FieldRegion("name")) == 1,
		"name region recomputed exactly once", ip.RegionCallCount(formerr.FieldRegion("name")))
	c.check(ip.RegionCallCount(formerr.FieldRegion("email")) == 2,
		"email region recomputed twice (init + delete)", ip.RegionCallCount(formerr.FieldRegion("email")))
	emailView := delta.Presentation.FieldViewByKey("email")
	c.check(emailView != nil && emailView.PrimaryID == "e-email-2",
		"email survives via the other source with merged winner", emailView != nil)
}

// scriptedBatchWorker is a CLI-local Go interface stub for the batch worker.
type scriptedBatchWorker struct {
	calls        map[string]int
	failFirstTry map[string]bool
	alwaysFail   map[string]bool
}

func (w *scriptedBatchWorker) Process(record formerr.BatchRecord) (*formerr.ItemOutput, error) {
	w.calls[record.ID]++
	attempt := w.calls[record.ID]
	if w.alwaysFail[record.ID] {
		return nil, fmt.Errorf("permanent failure %s", record.ID)
	}
	if w.failFirstTry[record.ID] && attempt == 1 {
		return nil, fmt.Errorf("transient failure %s", record.ID)
	}
	return &formerr.ItemOutput{ID: record.ID, Locale: record.Locale}, nil
}

// 6. Batch keeps success/failure separate; retry never re-executes successes.
func demoBatchRetry(c *demoChecker) {
	c.section("6. 批量记录分别保留成功/失败项，重试不重复执行")
	worker := &scriptedBatchWorker{
		calls:        map[string]int{},
		failFirstTry: map[string]bool{"b2": true},
		alwaysFail:   map[string]bool{"b3": true},
	}
	ledger := formerr.NewLedger()
	processor := formerr.NewBatchProcessor(formerr.NewPresenter(), ledger).WithWorker(worker.Process)
	records := []formerr.BatchRecord{
		{ID: "b1", Locale: "zh-CN", Error: formerr.ErrorRecord{Field: "email", Code: "validation.email"}},
		{ID: "b2", Locale: "en-US", Error: formerr.ErrorRecord{Field: "name", Code: "validation.required"}},
		{ID: "b3", Locale: "ja-JP", Error: formerr.ErrorRecord{Field: "age", Code: "validation.number"}},
		{ID: "b4", Locale: "zh-CN", Error: formerr.ErrorRecord{Field: "phone", Code: "unknown.code.demo", Params: i18n.Params{"k": "v"}}},
	}
	first := processor.Process(records)
	ok1, fail1 := first.PartitionIDs()
	c.check(sameStringSet(ok1, []string{"b1", "b4"}) && sameStringSet(fail1, []string{"b2", "b3"}),
		"first batch partitions successes and failures", ok1, fail1)

	second := processor.Process(records)
	ok2, fail2 := second.PartitionIDs()
	c.check(sameStringSet(ok2, []string{"b1", "b4", "b2"}) && sameStringSet(fail2, []string{"b3"}),
		"retry recovers transient b2; permanent b3 remains failed", ok2, fail2)
	c.check(ledger.ExecutionCount("b1") == 1 && ledger.ExecutionCount("b4") == 1,
		"successful items executed exactly once despite retry", ledger.ExecutionCount("b1"), ledger.ExecutionCount("b4"))
	c.check(worker.calls["b2"] == 2 && worker.calls["b3"] == 2,
		"failed items are retried (b2 recovers, b3 keeps failing)", worker.calls["b2"], worker.calls["b3"])

	retry := processor.RetryFailed(records)
	_, retryFailed := retry.PartitionIDs()
	c.check(len(retry.Failed) == 1 && retryFailed[0] == "b3" && ledger.ExecutionCount("b1") == 1,
		"RetryFailed touches only remaining failures and not successes", retryFailed)
}

// candidateStubLoader is a Go interface stub for i18n.CatalogLoader that takes
// the exception branch; ResolveCatalog ranks returned candidates by version.
type candidateStubLoader struct{ err error }

func (s *candidateStubLoader) Load(locale string) (*i18n.Catalog, error) {
	return nil, s.err
}

// 7. Interface stub returns candidates on the exception branch; version compare
// selects the highest compatible catalog schema.
func demoVersionCandidates(c *demoChecker) {
	c.section("7. Go 接口桩异常分支返回候选并按版本比较选择")
	required, err := i18n.ParseVersion("1.1.0")
	if err != nil {
		c.check(false, "parse required version", err.Error())
		return
	}
	c.check(i18n.Version{Major: 1, Minor: 10, Patch: 0}.Compare(i18n.Version{Major: 1, Minor: 9, Patch: 0}) > 0,
		"semver numeric comparison 1.10 > 1.9")
	candidates := []*i18n.Catalog{
		{Locale: "en-US", SchemaVersion: "1.0.0", Messages: map[i18n.Code]string{}},
		{Locale: "en-US", SchemaVersion: "1.2.0", Messages: map[i18n.Code]string{}},
		{Locale: "en-US", SchemaVersion: "1.10.0", Messages: map[i18n.Code]string{}},
		{Locale: "en-US", SchemaVersion: "2.0.0", Messages: map[i18n.Code]string{}},
		{Locale: "ja-JP", SchemaVersion: "1.9.0", Messages: map[i18n.Code]string{}},
	}
	selection, err := i18n.ResolveCatalog("en-US", &candidateStubLoader{err: errors.New("stub: source down")}, candidates, required)
	if err != nil {
		c.check(false, "resolve candidates", err.Error())
		return
	}
	c.check(selection.Selected == "candidate" && selection.Catalog.SchemaVersion == "1.10.0",
		"selected highest version-compatible candidate 1.10.0", selection.Selected, selection.Catalog.SchemaVersion)
}

func sameStringSet(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]int{}
	for _, value := range got {
		seen[value]++
	}
	for _, value := range want {
		seen[value]--
		if seen[value] < 0 {
			return false
		}
	}
	return true
}
