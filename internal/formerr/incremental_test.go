package formerr_test

import (
	"strings"
	"testing"

	"formerr/internal/formerr"
	"formerr/internal/i18n"
)

func incrementalFixture() ([]formerr.Source, []formerr.ErrorRecord) {
	sources := []formerr.Source{
		{ID: "src-validation", Name: "validation rules"},
		{ID: "src-profile", Name: "profile service"},
	}
	records := []formerr.ErrorRecord{
		{ID: "e-email", Field: "email", Code: "validation.email", Severity: formerr.SeverityError, SourceID: "src-validation"},
		{ID: "e-name", Field: "name", Code: "validation.required", Severity: formerr.SeverityWarning, SourceID: "src-profile"},
	}
	return sources, records
}

// sharedFieldFixture has two sources contributing to the same email field,
// plus an unrelated name field owned by the profile source.
func sharedFieldFixture() ([]formerr.Source, []formerr.ErrorRecord) {
	sources := []formerr.Source{
		{ID: "src-validation", Name: "validation rules"},
		{ID: "src-profile", Name: "profile service"},
	}
	records := []formerr.ErrorRecord{
		{ID: "e-email-1", Field: "email", Code: "validation.email", Severity: formerr.SeverityError, SourceID: "src-validation"},
		{ID: "e-email-2", Field: "email", Code: "validation.pattern", Params: i18n.Params{"pattern": "^[a-z]+@example.com$"}, Severity: formerr.SeverityWarning, SourceID: "src-profile"},
		{ID: "e-name", Field: "name", Code: "validation.required", Severity: formerr.SeverityWarning, SourceID: "src-profile"},
	}
	return sources, records
}

// TestIncremental_DeleteSource_OnlyAffectedRegions is the core incremental
// requirement: deleting a source object invalidates only its fields plus the
// global summary/focus regions; the unrelated field region is cache-served.
// Here the affected email field survives because another source still feeds it.
func TestIncremental_DeleteSource_OnlyAffectedRegions(t *testing.T) {
	ip := formerr.NewIncrementalPresenter(formerr.NewPresenter(), "zh-CN")
	sources, records := sharedFieldFixture()

	initDelta, err := ip.Sync("zh-CN", sources, records)
	if err != nil {
		t.Fatal(err)
	}
	if len(initDelta.RecomputedRegions) != 4 { // field:email, field:name, summary, focus
		t.Fatalf("init recomputed = %v", initDelta.RecomputedRegions)
	}
	if ip.RegionCallCount(formerr.FieldRegion("name")) != 1 {
		t.Fatal("initial name region should be computed once")
	}

	delta, err := ip.DeleteSource("src-validation")
	if err != nil {
		t.Fatal(err)
	}

	if len(delta.AffectedFields) != 1 || delta.AffectedFields[0] != "email" {
		t.Errorf("AffectedFields = %v, want [email]", delta.AffectedFields)
	}

	recomputed := regionSet(delta.RecomputedRegions)
	cached := regionSet(delta.CachedRegions)
	if !recomputed[formerr.FieldRegion("email")] {
		t.Errorf("email region should be recomputed: %v", delta.RecomputedRegions)
	}
	if !recomputed[formerr.RegionSummary] || !recomputed[formerr.RegionFocus] {
		t.Errorf("summary/focus should be recomputed: %v", delta.RecomputedRegions)
	}
	if !cached[formerr.FieldRegion("name")] {
		t.Errorf("unrelated name region should be cached: recomputed=%v cached=%v", delta.RecomputedRegions, delta.CachedRegions)
	}

	if got := ip.RegionCallCount(formerr.FieldRegion("name")); got != 1 {
		t.Errorf("name region recomputed %d times, want 1 (cache hit after delete)", got)
	}
	if got := ip.RegionCallCount(formerr.FieldRegion("email")); got != 2 {
		t.Errorf("email region recomputed %d times, want 2 (init + delete)", got)
	}
	if got := ip.RegionCallCount(formerr.RegionSummary); got != 2 {
		t.Errorf("summary calls = %d, want 2", got)
	}

	presentation := delta.Presentation
	emailView := presentation.FieldViewByKey("email")
	if emailView == nil {
		t.Fatal("email field should survive via src-profile record")
	}
	if emailView.Count != 1 || emailView.PrimaryID != "e-email-2" {
		t.Errorf("email after delete = count %d primary %q; want 1 / e-email-2", emailView.Count, emailView.PrimaryID)
	}
	if !strings.Contains(emailView.Message, "^[a-z]+@example.com$") {
		t.Errorf("remaining email message should interpolate pattern param: %q", emailView.Message)
	}
	nameView := presentation.FieldViewByKey("name")
	if nameView == nil || !nameView.HasError || nameView.Message == "" {
		t.Fatalf("name field should remain rendered: %+v", nameView)
	}
	if presentation.Focus == nil || presentation.Focus.Field != "email" || presentation.Focus.Selector != "#field-email" {
		t.Errorf("focus after delete = %+v, want email/#field-email", presentation.Focus)
	}
	if presentation.Summary.TotalErrors != 2 || presentation.Summary.FieldCount != 2 {
		t.Errorf("summary = %+v, want 2 errors / 2 fields", presentation.Summary)
	}

	before := ip.RegionCallCount(formerr.FieldRegion("name"))
	if _, err := ip.Presentation(); err != nil {
		t.Fatal(err)
	}
	if after := ip.RegionCallCount(formerr.FieldRegion("name")); after != before {
		t.Errorf("idle Presentation recomputed name region: %d -> %d", before, after)
	}
}

// TestIncremental_DeleteSource_RemovesDisappearedField covers the case where the
// deleted source owned the only record of a field: the field region is dropped
// from the assembly and the unrelated region stays cached.
func TestIncremental_DeleteSource_RemovesDisappearedField(t *testing.T) {
	ip := formerr.NewIncrementalPresenter(formerr.NewPresenter(), "zh-CN")
	sources, records := incrementalFixture() // email owned by src-validation, name by src-profile
	if _, err := ip.Sync("zh-CN", sources, records); err != nil {
		t.Fatal(err)
	}
	delta, err := ip.DeleteSource("src-validation")
	if err != nil {
		t.Fatal(err)
	}
	if delta.Presentation.FieldViewByKey("email") != nil {
		t.Error("email field should be removed when its only source is deleted")
	}
	if delta.Presentation.FieldViewByKey("name") == nil {
		t.Error("name field should remain")
	}
	if regionSet(delta.CachedRegions)[formerr.FieldRegion("name")] != true {
		t.Errorf("name region should be cached: %v", delta.CachedRegions)
	}
	if got := ip.RegionCallCount(formerr.FieldRegion("name")); got != 1 {
		t.Errorf("name recomputed %d times, want 1", got)
	}
	if delta.Presentation.Focus == nil || delta.Presentation.Focus.Field != "name" {
		t.Errorf("focus should relocate to surviving name: %+v", delta.Presentation.Focus)
	}
}

// TestIncremental_LanguageSwitchRecomputesAllMessageRegions verifies switching
// language invalidates every field region (messages all change) while the
// field set and focus identity stay stable.
func TestIncremental_LanguageSwitchRecomputesAllMessageRegions(t *testing.T) {
	ip := formerr.NewIncrementalPresenter(formerr.NewPresenter(), "zh-CN")
	sources, records := incrementalFixture()
	if _, err := ip.Sync("zh-CN", sources, records); err != nil {
		t.Fatal(err)
	}
	delta, err := ip.SetLocale("en-US")
	if err != nil {
		t.Fatal(err)
	}
	if len(delta.CachedRegions) != 0 {
		t.Errorf("language switch should recompute all regions, cached=%v", delta.CachedRegions)
	}
	if ip.RegionCallCount(formerr.FieldRegion("email")) != 2 || ip.RegionCallCount(formerr.FieldRegion("name")) != 2 {
		t.Errorf("both field regions should recompute once on locale switch: email=%d name=%d",
			ip.RegionCallCount(formerr.FieldRegion("email")), ip.RegionCallCount(formerr.FieldRegion("name")))
	}
	presentation := delta.Presentation
	if presentation.Locale != "en-US" {
		t.Errorf("locale = %q", presentation.Locale)
	}
	if presentation.Focus.Field != "email" || presentation.Focus.Selector != "#field-email" {
		t.Errorf("focus changed on language switch: %+v", presentation.Focus)
	}
	if !strings.Contains(presentation.Fields[0].Message, "valid email") {
		t.Errorf("en message not rendered: %q", presentation.Fields[0].Message)
	}
}

// TestIncremental_UpsertSourceAffectsOnlyItsFields covers replacing a source's
// records with a new field set.
func TestIncremental_UpsertSourceAffectsOnlyItsFields(t *testing.T) {
	ip := formerr.NewIncrementalPresenter(formerr.NewPresenter(), "en-US")
	sources, records := incrementalFixture()
	if _, err := ip.Sync("en-US", sources, records); err != nil {
		t.Fatal(err)
	}
	delta, err := ip.UpsertSource(
		formerr.Source{ID: "src-validation", Name: "validation rules v2"},
		[]formerr.ErrorRecord{{ID: "e-phone", Field: "phone", Code: "validation.required", Severity: formerr.SeverityError}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !regionSet(delta.RecomputedRegions)[formerr.FieldRegion("phone")] {
		t.Errorf("new phone region recomputed: %v", delta.RecomputedRegions)
	}
	if regionSet(delta.RecomputedRegions)[formerr.FieldRegion("name")] {
		t.Errorf("name region should stay cached when another source is upserted: %v", delta.RecomputedRegions)
	}
	if ip.RegionCallCount(formerr.FieldRegion("name")) != 1 {
		t.Errorf("name recomputed %d times", ip.RegionCallCount(formerr.FieldRegion("name")))
	}
	if delta.Presentation.FieldViewByKey("email") != nil {
		t.Error("old email record of replaced source should be gone")
	}
	if delta.Presentation.FieldViewByKey("phone") == nil || delta.Presentation.FieldViewByKey("name") == nil {
		t.Error("phone (new) and name (untouched source) should both be present")
	}
}

func regionSet(regions []formerr.RegionKey) map[formerr.RegionKey]bool {
	set := make(map[formerr.RegionKey]bool, len(regions))
	for _, region := range regions {
		set[region] = true
	}
	return set
}
