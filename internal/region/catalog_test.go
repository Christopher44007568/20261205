package region

import "testing"

func TestCatalogContracts(t *testing.T) {
	for _, format := range Catalog() {
		if format.Dir != "ltr" && format.Dir != "rtl" {
			t.Fatalf("%s has invalid dir %q", format.Code, format.Dir)
		}
		if len(format.Fields) < 3 {
			t.Fatalf("%s has too few fields", format.Code)
		}
		seen := map[string]bool{}
		for _, field := range format.Fields {
			if seen[field.Key] {
				t.Fatalf("%s defines duplicate field %s", format.Code, field.Key)
			}
			seen[field.Key] = true
			if field.Labels["en"] == "" {
				t.Fatalf("%s field %s missing English label", format.Code, field.Key)
			}
		}
		if !seen[format.Postal.Key] {
			t.Fatalf("%s postal key %s not present in fields", format.Code, format.Postal.Key)
		}
		for _, line := range format.Preview {
			for _, key := range line.Keys {
				if !seen[key] {
					t.Fatalf("%s preview references unknown field %s", format.Code, key)
				}
			}
		}
	}
}

func TestRTLRegions(t *testing.T) {
	rtl := map[string]bool{}
	for _, format := range Catalog() {
		if format.Dir == "rtl" {
			rtl[format.Code] = true
		}
	}
	for _, code := range []string{"SA", "AE", "IL"} {
		if !rtl[code] {
			t.Fatalf("%s must be an RTL region", code)
		}
	}
}

func TestByCode(t *testing.T) {
	if _, err := ByCode("US"); err != nil {
		t.Fatalf("US lookup failed: %v", err)
	}
	if _, err := ByCode("nope"); err == nil {
		t.Fatal("expected unknown region error")
	}
}
