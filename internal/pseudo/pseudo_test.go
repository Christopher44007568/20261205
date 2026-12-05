package pseudo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type goldenFixture struct {
	AlgorithmVersion string `json:"algorithmVersion"`
	Cases            []struct {
		Name        string  `json:"name"`
		Source      string  `json:"source"`
		Ratio       float64 `json:"ratio"`
		Golden      string  `json:"golden"`
		Fingerprint string  `json:"fingerprint"`
	} `json:"cases"`
}

func loadGolden(t *testing.T) goldenFixture {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "cases.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden fixture: %v", err)
	}
	var fx goldenFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("parse golden fixture: %v", err)
	}
	if len(fx.Cases) == 0 {
		t.Fatal("golden fixture has no cases")
	}
	return fx
}

// TestGoldenParity pins the Go engine output to the JS-generated fixtures,
// proving the two implementations are byte-identical.
func TestGoldenParity(t *testing.T) {
	fx := loadGolden(t)
	for _, c := range fx.Cases {
		t.Run(c.Name, func(t *testing.T) {
			got := Render(c.Source, c.Ratio)
			if got.Text != c.Golden {
				t.Fatalf("golden mismatch\n source: %q ratio: %v\n got:  %q\n want: %q", c.Source, c.Ratio, got.Text, c.Golden)
			}
			if got.Fingerprint != c.Fingerprint {
				t.Fatalf("fingerprint = %s, want %s", got.Fingerprint, c.Fingerprint)
			}
			if !ProtectedPreserved(got) {
				t.Fatalf("protected tokens not preserved in order: %#v", got.Protected)
			}
		})
	}
}

func TestDeterministicRepeatedGeneration(t *testing.T) {
	sources := []string{
		"保存（Ctrl+S）",
		"欢迎 {userName}，点<a href=\"https://example.com\">这里</a>提交",
		"极端长度下仍要定位被截断的控件",
	}
	for _, src := range sources {
		first := Render(src, 2)
		for i := 0; i < 5; i++ {
			again := Render(src, 2)
			if again.Text != first.Text || again.Fingerprint != first.Fingerprint {
				t.Fatalf("non-deterministic render for %q (iter %d)", src, i)
			}
		}
	}
}

func TestRatioOneIsIdentity(t *testing.T) {
	src := "保存（Ctrl+S）欢迎 {name} 链接 https://example.com"
	got := Render(src, 1)
	if got.Text != src {
		t.Fatalf("ratio 1 must keep source verbatim:\n got:  %q\n want: %q", got.Text, src)
	}
}

func TestRatioMonotonicLength(t *testing.T) {
	src := "伪本地化预览会把界面字符串按所选膨胀比例确定性地拉长以检查布局"
	prev := Render(src, 1).PseudoRunes
	for _, ratio := range []float64{1.25, 1.5, 2, 3, 4, 8} {
		got := Render(src, ratio)
		if got.PseudoRunes < prev {
			t.Fatalf("length not monotonic at ratio %v: %d < %d", ratio, got.PseudoRunes, prev)
		}
		prev = got.PseudoRunes
	}
}

func TestExactLengthTargets(t *testing.T) {
	// A plain segment with n runes reaches exactly ceil(n*ratio) runes.
	src := "新建文档" // n=4
	cases := map[float64]int{1: 4, 1.25: 5, 1.5: 6, 2: 8, 3: 12, 8: 32}
	for ratio, want := range cases {
		got := Render(src, ratio)
		if got.PseudoRunes != want {
			t.Fatalf("ratio %v: pseudo runes = %d, want %d (text %q)", ratio, got.PseudoRunes, want, got.Text)
		}
	}
}

func TestProtectedTokensNoDuplicateNoLoss(t *testing.T) {
	srcs := []string{
		"变量 {userName} 与 {count} 重复 {userName}",
		"快捷键 Ctrl+S 和 Ctrl+Shift+P 与 ⌘C",
		"链接 <a href=\"https://a.example/x\">A</a> 与 [B](https://b.example/y) 和 https://c.example/z",
		"printf %s %1$d %.2f %% 与 ${traceId}",
	}
	for _, src := range srcs {
		got := Render(src, 3)
		for _, value := range got.Protected {
			wantCount := CountOccurrences(src, value)
			gotCount := CountOccurrences(got.Text, value)
			if gotCount != wantCount {
				t.Fatalf("token %q count changed: source %d output %d\noutput: %q", value, wantCount, gotCount, got.Text)
			}
		}
		if !ProtectedPreserved(got) {
			t.Fatalf("ordered preservation failed for %q -> %q", src, got.Text)
		}
	}
}

func TestSwitchingRatioKeepsProtectedSequence(t *testing.T) {
	src := "保存（Ctrl+S）：{userName} 请访问 https://example.com 或 [文档](https://d.example)"
	base := Render(src, 1.5)
	for _, ratio := range Ratios {
		got := Render(src, ratio)
		if len(got.Protected) != len(base.Protected) {
			t.Fatalf("ratio %v changed protected token count", ratio)
		}
		for i, v := range base.Protected {
			if got.Protected[i] != v {
				t.Fatalf("ratio %v token %d changed: %q vs %q", ratio, i, got.Protected[i], v)
			}
		}
		if !ProtectedPreserved(got) {
			t.Fatalf("ratio %v lost a protected token", ratio)
		}
	}
}

func TestTokenizerCategories(t *testing.T) {
	tests := []struct {
		src  string
		want map[string]int
	}{
		{"保存（Ctrl+S）", map[string]int{TokenShortcut: 1, TokenText: 2}},
		{"{name} 与 {{count}}", map[string]int{TokenVariable: 2, TokenText: 1}},
		{"<a href=\"u\">x</a>", map[string]int{TokenLink: 1}},
		{"[x](https://y)", map[string]int{TokenLink: 1}},
		{"https://a.b/c", map[string]int{TokenLink: 1}},
		{"F5 与 Esc 与 Ctrl+Shift+P", map[string]int{TokenShortcut: 3, TokenText: 2}},
		{"Ctrl+,", map[string]int{TokenShortcut: 1}},
		{"普通英文 Table 与 F50 不应误判", map[string]int{TokenShortcut: 0}},
	}
	for _, tc := range tests {
		counts := map[string]int{}
		for _, tok := range Tokenize(tc.src) {
			counts[tok.Type]++
		}
		for kind, want := range tc.want {
			if counts[kind] != want {
				t.Errorf("%q: %s count = %d, want %d (tokens: %#v)", tc.src, kind, counts[kind], want, Tokenize(tc.src))
			}
		}
	}
}

func TestExtremeRatioLength(t *testing.T) {
	src := "极端长度下仍能定位被截断的控件" // 15 runes
	got := Render(src, 8)
	if got.PseudoRunes != 15*8 {
		t.Fatalf("extreme length = %d, want %d", got.PseudoRunes, 15*8)
	}
}
