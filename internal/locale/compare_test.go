package locale

import "testing"

func basePkg() PackageInput {
	return PackageInput{
		Name:     "en.json",
		Language: "en",
		Content: `{
			"greeting": "Hello {name}",
			"items": "{count, plural, one {# item} other {# items}}",
			"old_title": "Welcome",
			"shared": "Same {value}"
		}`,
	}
}

func TestCompareSeparatesRenameFromMissingAndExtra(t *testing.T) {
	req := CompareRequest{
		BaseName: "en",
		Base:     basePkg(),
		Packages: []PackageInput{{
			Name:     "zh.json",
			Language: "zh",
			Content: `{
				"greeting": "你好 {name}",
				"items": "{count, plural, other {# 项}}",
				"new_title": "Welcome",
				"shared": "Same {value}",
				"brand_new": "extra"
			}`,
		}},
	}
	report := Compare(req)
	if report.Summary.ParseFailed != 0 {
		t.Fatalf("unexpected parse failures: %d", report.Summary.ParseFailed)
	}
	pr := report.Packages[0]

	if len(pr.Renames) != 1 || pr.Renames[0].OldKey != "old_title" ||
		pr.Renames[0].NewKey != "new_title" {
		t.Fatalf("rename not detected separately: %+v", pr.Renames)
	}
	if len(pr.MissingKeys) != 0 {
		t.Fatalf("renamed key must not appear in missing: %v", pr.MissingKeys)
	}
	if len(pr.ExtraKeys) != 1 || pr.ExtraKeys[0] != "brand_new" {
		t.Fatalf("renamed key must not appear in extra: %v", pr.ExtraKeys)
	}
	if pr.Summary.Renames != 1 || pr.Summary.MissingKeys != 0 || pr.Summary.ExtraKeys != 1 {
		t.Fatalf("summary counts wrong: %+v", pr.Summary)
	}
}

func TestCompareIsolatesBrokenPackageButParsesOthers(t *testing.T) {
	req := CompareRequest{
		BaseName: "en",
		Base:     basePkg(),
		Packages: []PackageInput{
			{Name: "broken.json", Language: "xx", Content: `{"greeting": "oops",`},
			{
				Name:     "ok.json",
				Language: "en",
				Content:  `{"greeting": "Hi {name}"}`,
			},
		},
	}
	report := Compare(req)
	if report.Summary.ParseFailed != 1 {
		t.Fatalf("want 1 parse failure, got %d", report.Summary.ParseFailed)
	}
	if report.Packages[0].ParseError == nil {
		t.Fatal("broken package must carry its own parse error")
	}
	if report.Packages[1].ParseError != nil {
		t.Fatal("valid package must not be blocked by the broken one")
	}
	if len(report.Packages[1].MissingKeys) == 0 {
		t.Fatal("valid package should still be compared for missing keys")
	}
}

func TestCompareReportsVariableDiffsBothDirections(t *testing.T) {
	req := CompareRequest{
		BaseName: "en",
		Base:     basePkg(),
		Packages: []PackageInput{{
			Name:     "fr.json",
			Language: "fr",
			Content:  `{"greeting": "Bonjour {name} {extra}"}`,
		}},
	}
	pr := Compare(req).Packages[0]
	if len(pr.VariableDiffs) != 1 {
		t.Fatalf("want 1 variable diff, got %d", len(pr.VariableDiffs))
	}
	diff := pr.VariableDiffs[0]
	if diff.Key != "greeting" || len(diff.Extra) != 1 || diff.Extra[0] != "extra" {
		t.Fatalf("unexpected variable diff: %+v", diff)
	}
}

func TestComparePluralMismatchAndLanguageRuleViolation(t *testing.T) {
	req := CompareRequest{
		BaseName: "en",
		Base:     basePkg(),
		Packages: []PackageInput{{
			Name: "ru.json",
			// 相对基准缺少 other，且 zh 不允许 one 分类（规则违规）。
			Language: "zh",
			Content:  `{"items": "{count, plural, one {# 个}}"}`,
		}},
	}
	pr := Compare(req).Packages[0]
	if len(pr.PluralDiffs) != 1 {
		t.Fatalf("want 1 plural diff, got %d", len(pr.PluralDiffs))
	}
	diff := pr.PluralDiffs[0]
	if diff.ArgName != "count" || !containsTag(diff.MissingTags, "other") {
		t.Fatalf("missing other not reported: %+v", diff)
	}
	if !diff.RuleViolated || !containsTag(diff.RuleTags, "other") {
		t.Fatalf("CLDR rule violation not flagged: %+v", diff)
	}
}

func TestCompareOneRecheckUpdatesOnlyThatSummary(t *testing.T) {
	req := CompareRequest{
		BaseName: "en",
		Base:     basePkg(),
		Packages: []PackageInput{
			{Name: "a.json", Language: "en", Content: `{"greeting": "Hi {name}"}`},
			{Name: "b.json", Language: "en", Content: `{broken`},
		},
	}
	report := Compare(req)
	if report.Summary.ParseFailed != 1 {
		t.Fatalf("want 1 failure initially, got %d", report.Summary.ParseFailed)
	}

	// 修复 b.json：仅重算该包，再重建总体汇总；a.json 报告保持不变。
	base, _ := ParsePackage(req.Base.Content)
	fixed := PackageInput{Name: "b.json", Language: "en", Content: `{"greeting": "Hi {name}"}`}
	beforeA := report.Packages[0]
	report.Packages[1] = CompareOne(base, req.BaseName, fixed)
	report.Summary = RebuildSummary(report.Packages)

	if report.Summary.ParseFailed != 0 {
		t.Fatalf("want 0 failures after fix, got %d", report.Summary.ParseFailed)
	}
	if report.Packages[0].Summary != beforeA.Summary {
		t.Fatal("recheck of one package must not modify other package summary")
	}
}

func TestBaseParseFailureMarksEveryPackageExplicitly(t *testing.T) {
	req := CompareRequest{
		BaseName: "en",
		Base:     PackageInput{Name: "en.json", Content: `{broken`},
		Packages: []PackageInput{
			{Name: "a.json", Content: `{}`},
		},
	}
	report := Compare(req)
	if report.Summary.ParseFailed != 1 {
		t.Fatalf("base failure must surface as explicit failure, got %+v", report.Summary)
	}
	if report.Packages[0].ParseError == nil {
		t.Fatal("package must carry explicit error, not a fake-success empty report")
	}
}
