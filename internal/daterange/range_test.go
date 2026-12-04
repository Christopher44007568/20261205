package daterange

import "testing"

func TestComputeBoundaries(t *testing.T) {
	req := Request{
		StartDate: "2026-03-10",
		EndDate:   "2026-03-12",
		Timezone:  "Asia/Shanghai",
		Locale:    "zh-CN",
	}
	b, err := Compute(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, want := b.StartString, "2026-03-09T16:00:00Z"; got != want {
		t.Errorf("start = %s, want %s", got, want)
	}
	if got, want := b.EndString, "2026-03-12T16:00:00Z"; got != want {
		t.Errorf("end = %s, want %s", got, want)
	}
}

func TestTimezoneSwitchKeepsLocalDatesShiftsBoundaries(t *testing.T) {
	local := Request{StartDate: "2026-03-10", EndDate: "2026-03-10"}

	shanghai := local
	shanghai.Timezone = "Asia/Shanghai"
	la := local
	la.Timezone = "America/Los_Angeles"

	bSH, err := Compute(shanghai)
	if err != nil {
		t.Fatal(err)
	}
	bLA, err := Compute(la)
	if err != nil {
		t.Fatal(err)
	}

	if bSH.StartString == bLA.StartString {
		t.Fatalf("expected different UTC boundaries across timezones, both %s", bSH.StartString)
	}
	if got, want := bLA.StartString, "2026-03-10T07:00:00Z"; got != want {
		t.Errorf("LA start = %s, want %s", got, want)
	}
}

func TestDSTSpringForward(t *testing.T) {
	// New York springs forward on 2026-03-08; midnight still exists in the
	// wall clock and the boundary must land at 05:00 UTC (UTC-4 after DST).
	req := Request{
		StartDate: "2026-03-08",
		EndDate:   "2026-03-08",
		Timezone:  "America/New_York",
	}
	b, err := Compute(req)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := b.StartString, "2026-03-08T05:00:00Z"; got != want {
		t.Errorf("DST start = %s, want %s", got, want)
	}
}

func TestRejectEndBeforeStart(t *testing.T) {
	req := Request{
		StartDate: "2026-03-12",
		EndDate:   "2026-03-10",
		Timezone:  "Asia/Shanghai",
	}
	_, err := Compute(req)
	if err == nil {
		t.Fatal("expected validation error")
	}
	verr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}
	found := false
	for _, f := range verr.Fields {
		if f.Field == FieldEnd && f.Code == CodeEndBeforeStart {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected END_BEFORE_START field error, got %+v", verr.Fields)
	}
}

func TestSingleDayRangeIsValid(t *testing.T) {
	req := Request{
		StartDate: "2026-03-10",
		EndDate:   "2026-03-10",
		Timezone:  "UTC",
	}
	b, err := Compute(req)
	if err != nil {
		t.Fatalf("same-day range should be valid: %v", err)
	}
	if !b.EndUTC.After(b.StartUTC) {
		t.Fatal("end boundary must be after start boundary")
	}
}

func TestValidateAggregatesAllProblems(t *testing.T) {
	verr := Validate(Request{StartDate: "10/03/2026", Timezone: "Mars/Olympus"})
	if verr == nil {
		t.Fatal("expected validation error")
	}
	seen := map[string]bool{}
	for _, f := range verr.Fields {
		seen[f.Field] = true
	}
	for _, field := range []string{FieldStart, FieldEnd, FieldTimezone} {
		if !seen[field] {
			t.Errorf("expected error on %s, got %+v", field, verr.Fields)
		}
	}
}

func TestLocaleAliases(t *testing.T) {
	if !IsLocaleSupported("zh") || !IsLocaleSupported("ZH-CN") {
		t.Error("language aliases should be supported")
	}
	if IsLocaleSupported("fr-FR") {
		t.Error("fr-FR must not be supported")
	}
	if got := CanonicalLocale("zh"); got != "zh-CN" {
		t.Errorf("canonical = %s, want zh-CN", got)
	}
	if got := CanonicalLocale("fr-FR"); got != "en-US" {
		t.Errorf("fallback = %s, want en-US", got)
	}
}
