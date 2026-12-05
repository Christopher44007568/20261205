package fontscan

import "testing"

func TestRealFontCoverageDiagnostics(t *testing.T) {
	cases := []struct {
		name string
		path string
		r    rune
	}{
		{"dejavu-latin-A", "../../data/fonts/DejaVuSans.ttf", 'A'},
		{"dejavu-han", "../../data/fonts/DejaVuSans.ttf", '中'},
		{"droid-han", "../../data/fonts/DroidSansFallbackFull.ttf", '中'},
		{"droid-hangul", "../../data/fonts/DroidSansFallbackFull.ttf", '글'},
		{"droid-devanagari", "../../data/fonts/DroidSansFallbackFull.ttf", 'न'},
		{"droid-kana", "../../data/fonts/DroidSansFallbackFull.ttf", 'フ'},
		{"noto-sc-han", "../../data/fonts/NotoSansSC-Regular.otf", '中'},
		{"noto-sc-hangul", "../../data/fonts/NotoSansSC-Regular.otf", '글'},
		{"dejavu-emoji", "../../data/fonts/DejaVuSans.ttf", '🦊'},
	}
	for _, tc := range cases {
		font, err := Open(tc.name, tc.path, "ttf")
		if err != nil {
			t.Fatalf("%s open: %v", tc.name, err)
		}
		evidence := font.CheckRune(tc.r)
		t.Logf("%s U+%04X family=%q upm=%d cmaps=%d evidence=%+v",
			tc.name, tc.r, font.FamilyName, font.UnitsPerEm, len(font.Cmaps), evidence)
		for _, sub := range font.Cmaps {
			glyph, mapped := sub.lookup(tc.r)
			t.Logf("  subtable platform=%d encoding=%d format=%d offset=%d mapped=%v glyph=%d",
				sub.PlatformID, sub.EncodingID, sub.Format, sub.Offset, mapped, glyph)
		}
	}
}
