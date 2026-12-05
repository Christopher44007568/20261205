package filename

import (
	"strings"
	"testing"
)

func baseInput() Input {
	return Input{
		Title:        "年度合规报告",
		LanguageCode: "zh-CN",
		DocTypeID:    "report",
		Version:      "v2.1",
		Date:         "20261205",
		Platform:     PlatformPortable,
	}
}

func TestBuildBasicName(t *testing.T) {
	result := Build(baseInput())
	want := "年度合规报告_Report_zh-CN_v2.1_20261205.pdf"
	if result.FileName != want {
		t.Fatalf("got %q want %q", result.FileName, want)
	}
	if result.Ext != ".pdf" || result.BaseName != strings.TrimSuffix(want, ".pdf") {
		t.Fatalf("stem/ext split wrong: %+v", result)
	}
}

func TestBuildSequenceSuffix(t *testing.T) {
	first := baseInput()
	first.Sequence = 1
	if got := Build(first).FileName; strings.Contains(got, "_01") {
		t.Fatalf("first download must not carry a suffix: %q", got)
	}
	third := baseInput()
	third.Sequence = 3
	if got := Build(third).FileName; !strings.HasSuffix(strings.TrimSuffix(got, ".pdf"), "_03") {
		t.Fatalf("third download must carry _03: %q", got)
	}
}

func TestBuildCleansEveryComponent(t *testing.T) {
	in := baseInput()
	in.Title = "market: report/2026?\u200F"
	in.Version = "v3/0"
	result := Build(in)
	for _, illegal := range []string{":", "/", "?", "\u200F"} {
		if strings.Contains(result.FileName, illegal) {
			t.Fatalf("illegal %q survived in %q", illegal, result.FileName)
		}
	}
	if !contains(result.Warnings, "removed_direction_control_chars") ||
		!contains(result.Warnings, "replaced_illegal_characters") {
		t.Fatalf("missing sanitization warnings: %v", result.Warnings)
	}
}

func TestBuildUnknownFallbacks(t *testing.T) {
	in := baseInput()
	in.LanguageCode = "xx-unknown"
	in.DocTypeID = "mystery"
	result := Build(in)
	if !contains(result.Warnings, "unknown_language_fallback_en") ||
		!contains(result.Warnings, "unknown_doctype_fallback_bin") {
		t.Fatalf("expected fallback warnings, got %v", result.Warnings)
	}
	if !strings.HasSuffix(result.FileName, ".bin") {
		t.Fatalf("expected .bin fallback, got %q", result.FileName)
	}
}

func TestBuildPlatformDifferences(t *testing.T) {
	in := baseInput()
	in.Title = "names: with\\illegal|chars"
	windows := Build(in)
	if strings.ContainsAny(windows.FileName, `:\|?*"<>`) {
		t.Fatalf("windows name still illegal: %q", windows.FileName)
	}
	in.Platform = PlatformLinux
	linux := Build(in)
	// Linux only forbids NUL and slash; the backslash/colon survive.
	if !strings.Contains(linux.FileName, ":") {
		t.Fatalf("linux should preserve colons: %q", linux.FileName)
	}
}

func TestCandidateNamesAreDistinct(t *testing.T) {
	in := baseInput()
	preferred := Build(in).FileName
	seen := map[string]bool{preferred: true}
	for number := 1; number <= 3; number++ {
		name := Candidate(in, number).FileName
		if seen[name] {
			t.Fatalf("duplicate candidate %q", name)
		}
		seen[name] = true
		if !strings.Contains(name, "_alt"+string(rune('0'+number))) {
			t.Fatalf("candidate %d missing alt tag: %q", number, name)
		}
	}
}

func TestBuildReservesExtensionRoom(t *testing.T) {
	in := baseInput()
	in.Title = strings.Repeat("字", 300)
	result := Build(in)
	if len([]rune(result.FileName)) > 255 {
		t.Fatalf("full name exceeds 255 runes: %d", len([]rune(result.FileName)))
	}
	if !strings.HasSuffix(result.FileName, ".pdf") {
		t.Fatalf("extension lost during truncation: %q", result.FileName)
	}
}
