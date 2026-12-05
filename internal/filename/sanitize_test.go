package filename

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitizeRemovesBidiControls(t *testing.T) {
	raw := "abc\u200Fdef\u202Eghi\u200Bj\uFEFFk"
	out := SanitizeComponent(raw, Rules(PlatformPortable))
	if strings.ContainsAny(out.Name, "\u200F\u202E\u200B\uFEFF") {
		t.Fatalf("direction controls remain in %q", out.Name)
	}
	if out.Name != "abcdefghijk" {
		t.Fatalf("unexpected cleaned name %q", out.Name)
	}
	if !contains(out.Warnings, "removed_direction_control_chars") {
		t.Fatalf("expected bidi warning, got %v", out.Warnings)
	}
}

func TestSanitizeReplacesIllegalCharacters(t *testing.T) {
	out := SanitizeComponent(`Q4: revenue/earnings? <final>*`, Rules(PlatformWindows))
	for _, illegal := range []string{":", "/", "?", "<", ">", "*"} {
		if strings.Contains(out.Name, illegal) {
			t.Fatalf("illegal rune %q survived in %q", illegal, out.Name)
		}
	}
	if !contains(out.Warnings, "replaced_illegal_characters") {
		t.Fatalf("expected replacement warning, got %v", out.Warnings)
	}
	// Collapsed runs must not produce multiple underscores.
	if strings.Contains(out.Name, "__") {
		t.Fatalf("consecutive underscores not collapsed in %q", out.Name)
	}
}

func TestSanitizeReservedNames(t *testing.T) {
	out := SanitizeComponent("CON", Rules(PlatformWindows))
	if out.Name != "file_CON" {
		t.Fatalf("reserved name not prefixed: %q", out.Name)
	}
	// Linux has no such restriction.
	if linux := SanitizeComponent("CON", Rules(PlatformLinux)); linux.Name != "CON" {
		t.Fatalf("linux should allow CON, got %q", linux.Name)
	}
	// Extension is ignored when comparing reserved base names.
	if ext := SanitizeComponent("nul.txt", Rules(PlatformWindows)); ext.Name != "file_nul.txt" {
		t.Fatalf("reserved base with extension mishandled: %q", ext.Name)
	}
}

func TestSanitizeTrailingDotsAndSpaces(t *testing.T) {
	out := SanitizeComponent("final draft...   ", Rules(PlatformWindows))
	if strings.HasSuffix(out.Name, ".") || strings.HasSuffix(out.Name, " ") {
		t.Fatalf("trailing dot/space remains: %q", out.Name)
	}
}

func TestSanitizeEmptyFallback(t *testing.T) {
	out := SanitizeComponent("///:::\u200F", Rules(PlatformPortable))
	if out.Name != "untitled" {
		t.Fatalf("expected untitled fallback, got %q", out.Name)
	}
	if !contains(out.Warnings, "empty_name_fallback") {
		t.Fatalf("expected fallback warning, got %v", out.Warnings)
	}
}

func TestSanitizeLengthLimits(t *testing.T) {
	long := strings.Repeat("a", 300)
	windows := SanitizeComponent(long, Rules(PlatformWindows))
	if utf8.RuneCountInString(windows.Name) != 255 {
		t.Fatalf("windows rune limit = %d", utf8.RuneCountInString(windows.Name))
	}
	// Multi-byte content must be truncated on rune boundaries for the byte limit.
	linuxRule := Rules(PlatformLinux)
	multi := SanitizeComponent(strings.Repeat("中", 200), linuxRule)
	if len(multi.Name) > 255 {
		t.Fatalf("linux byte limit exceeded: %d bytes", len(multi.Name))
	}
	if !utf8.ValidString(multi.Name) {
		t.Fatal("truncation split a multi-byte rune")
	}
}

func TestPortableIsIntersection(t *testing.T) {
	portable := Rules(PlatformPortable)
	for _, name := range []string{"a:b", `a\b`, "a|b", "LPT1"} {
		out := SanitizeComponent(name, portable)
		if strings.ContainsAny(out.Name, ":\\|") || out.Name == "LPT1" {
			t.Fatalf("portable name %q not universally safe (got %q)", name, out.Name)
		}
	}
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
