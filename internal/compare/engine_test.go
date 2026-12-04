package compare

import "testing"

func sampleRequest() Request {
	en := Bundle{Locale: "en", Name: "English", Items: map[string]string{
		"greeting": "Hello {{name}}, welcome to {{app}}",
		"logout":   "Log out",
		"long":     "This is a deliberately long English sentence for length checks",
	}}
	zh := Bundle{Locale: "zh", Name: "中文", Items: map[string]string{
		"greeting": "你好 {{name}}，欢迎使用 {{app}}",
		"logout":   "退出登录",
		"long":     "短",
	}}
	ar := Bundle{Locale: "ar", Name: "العربية", RTL: true, Items: map[string]string{
		"long":     "هذه جملة عربية طويلة جداً لاختبار الطول",
		"greeting": "مرحبا {{name}}",
	}}
	return Request{
		BaseLocale: "en",
		Locales:    []Bundle{en, zh, ar},
		Terms: []Term{{
			ID: "logout", Source: "Log out",
			Translations: map[string]string{"zh": "退出登录", "ar": "تسجيل الخروج"},
		}},
	}
}

func TestAlignsByKeyRegardlessOfOrder(t *testing.T) {
	respA, err := Run(sampleRequest(), "entry-1")
	if err != nil {
		t.Fatal(err)
	}
	// Go maps iterate in random order; repeated runs must still align by key
	// deterministically because the engine sorts the union of resource keys.
	respB, err := Run(sampleRequest(), "entry-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(respA.Rows) != len(respB.Rows) {
		t.Fatalf("row count differs: %d vs %d", len(respA.Rows), len(respB.Rows))
	}
	for i := range respA.Rows {
		if respA.Rows[i].Key != respB.Rows[i].Key {
			t.Fatalf("row %d key order mismatch: %s vs %s", i, respA.Rows[i].Key, respB.Rows[i].Key)
		}
		for j := range respA.Rows[i].Entries {
			a, b := respA.Rows[i].Entries[j], respB.Rows[i].Entries[j]
			if a.Locale != b.Locale || a.Value != b.Value || len(a.Diffs) != len(b.Diffs) {
				t.Fatalf("entry %s/%s not stable across bundle order", respA.Rows[i].Key, a.Locale)
			}
		}
	}
}

func TestVariableTermLengthAndMissingKey(t *testing.T) {
	resp, err := Run(sampleRequest(), "entry-1")
	if err != nil {
		t.Fatal(err)
	}
	rowByKey := map[string]Row{}
	for _, row := range resp.Rows {
		rowByKey[row.Key] = row
	}

	arGreeting := rowByKey["greeting"].Entries[2]
	found := false
	for _, diff := range arGreeting.Diffs {
		if diff.Type == "variable" && diff.Token == "app" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected missing variable app in ar greeting, got %+v", arGreeting.Diffs)
	}

	arLogout := rowByKey["logout"].Entries[2]
	found = false
	for _, diff := range arLogout.Diffs {
		if diff.Type == "missing-key" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected missing-key for ar/logout, got %+v", arLogout.Diffs)
	}

	zhLong := rowByKey["long"].Entries[1]
	found = false
	for _, diff := range zhLong.Diffs {
		if diff.Type == "length" && diff.DeltaPct < -30 {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected length diff on zh/long, got %+v", zhLong.Diffs)
	}

	for _, diff := range arGreeting.DiffSources {
		if diff.Entry != "entry-1" || diff.ResourceKey != "greeting" || diff.Origin != "compare" {
			t.Fatalf("unexpected diff source: %+v", diff)
		}
	}
	hasVarSpan := false
	for _, span := range arGreeting.Spans {
		if span.Kind == "variable" && span.Start == 11 {
			hasVarSpan = true
		}
	}
	if !hasVarSpan {
		t.Fatalf("expected variable highlight span, got %+v", arGreeting.Spans)
	}
}

func TestSwitchBaseRecomputesStats(t *testing.T) {
	req := sampleRequest()
	enResp, err := Run(req, "entry-en")
	if err != nil {
		t.Fatal(err)
	}
	req.BaseLocale = "ar"
	arResp, err := Run(req, "entry-ar")
	if err != nil {
		t.Fatal(err)
	}
	if enResp.BaseLocale != "en" || arResp.BaseLocale != "ar" {
		t.Fatal("base locale not switched")
	}
	if enResp.TotalDiffs == arResp.TotalDiffs {
		t.Fatalf("stats should change with base: both %d", enResp.TotalDiffs)
	}
	for _, row := range arResp.Rows {
		for _, entry := range row.Entries {
			if entry.Locale == "ar" && !entry.IsBase {
				t.Fatal("ar entry must be marked base after switch")
			}
		}
	}
}

func TestRejectsLocaleCount(t *testing.T) {
	req := sampleRequest()
	req.Locales = req.Locales[:2]
	if _, err := Run(req, "x"); err == nil {
		t.Fatal("expected error for fewer than 3 locales")
	}
}

func TestVariableNormalization(t *testing.T) {
	cases := map[string]string{
		"{{name}}": "name",
		"${name}":  "name",
		"{ name }": "name",
		"%1$s":     "%s",
		"%d":       "%d",
	}
	for raw, want := range cases {
		if got := normalizeVariable(raw); got != want {
			t.Fatalf("normalizeVariable(%q) = %q, want %q", raw, got, want)
		}
	}
}
