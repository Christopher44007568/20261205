package plural

import "testing"

func TestSelect(t *testing.T) {
	cases := []struct {
		locale string
		value  string
		want   Category
	}{
		{"en", "1", One},
		{"en", "0", Other},
		{"en", "2", Other},
		{"en", "1.0", Other}, // visible fraction digit means v=1
		{"zh", "1", Other},
		{"zh", "999", Other},
		{"pl", "1", One},
		{"pl", "2", Few},
		{"pl", "4", Few},
		{"pl", "5", Many},
		{"pl", "12", Many},
		{"pl", "13", Many},
		{"pl", "22", Few},
		{"pl", "23", Few},
		{"pl", "21", Many},
		{"pl", "1.5", Other},
		{"pl", "0", Many},
	}
	for _, c := range cases {
		if got := Select(c.locale, c.value); got != c.want {
			t.Errorf("Select(%q, %q) = %q, want %q", c.locale, c.value, got, c.want)
		}
	}
}

func TestUnknownLocaleFallsBackToOther(t *testing.T) {
	if got := Select("fr", "1"); got != Other {
		t.Fatalf("unknown locale should fall back to other, got %q", got)
	}
}
