package locale

import "testing"

func TestNormalizeCanonicalAndAliases(t *testing.T) {
	cases := []struct {
		raw       string
		canonical string
		alias     bool
	}{
		{"zh-CN", "zh-CN", false},
		{"zh_cn", "zh-CN", true},
		{"ZH-TW", "zh-TW", true},
		{"zh-Hant-TW", "zh-TW", true},
		{"en_US", "en-US", true},
		{"en-GB", "en-GB", false},
		{"ja_JP", "ja-JP", true},
		{"zh-Hans-CN", "zh-CN", true},
		{"ar-SA", "ar-SA", false},
	}
	for _, tc := range cases {
		got := Normalize(tc.raw)
		if !got.Valid || got.Canonical != tc.canonical {
			t.Fatalf("Normalize(%q) = %+v, want canonical %s valid", tc.raw, got, tc.canonical)
		}
		if got.AliasUsed != tc.alias {
			t.Fatalf("Normalize(%q) aliasUsed=%v, want %v", tc.raw, got.AliasUsed, tc.alias)
		}
	}
}

func TestNormalizeInvalidCodes(t *testing.T) {
	for _, raw := range []string{"", "zz-ZZ", "zh--CN", "zh-CN-99", "klingon", "zh_CN#"} {
		got := Normalize(raw)
		if got.Valid {
			t.Fatalf("Normalize(%q) unexpectedly valid -> %s", raw, got.Canonical)
		}
		if len(got.Reasons) == 0 {
			t.Fatalf("Normalize(%q) should provide reasons", raw)
		}
	}
}

func TestRegionalVariantDetection(t *testing.T) {
	macro, ok := IsRegionalVariantConflict([]string{"zh-CN", "zh-TW", "zh-HK"})
	if !ok || macro != "zh" {
		t.Fatalf("expected zh regional variant conflict, got macro=%q ok=%v", macro, ok)
	}
	if _, ok := IsRegionalVariantConflict([]string{"zh-CN", "en-US"}); ok {
		t.Fatal("different macros must not be classified as regional variant")
	}
	if _, ok := IsRegionalVariantConflict([]string{"zh-CN", "zh-CN"}); ok {
		t.Fatal("identical codes are not a conflict")
	}
	if Direction("ar-SA") != "rtl" || Direction("zh-CN") != "ltr" {
		t.Fatal("direction lookup wrong")
	}
	if DisplayName("zh-TW") == "" || DisplayName("unknown") != "unknown" {
		t.Fatal("display name lookup wrong")
	}
}
