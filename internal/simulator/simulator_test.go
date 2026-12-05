package simulator

import (
	"context"
	"regexp"
	"testing"

	"uid5-0030/internal/region"
)

func TestGenerateIsReproducible(t *testing.T) {
	ctx := context.Background()
	first, err := Generate(ctx, "JP", "seed-A")
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	second, err := Generate(ctx, "JP", "seed-A")
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if first.Checksum != second.Checksum {
		t.Fatalf("checksum drift: %s vs %s", first.Checksum, second.Checksum)
	}
	if len(first.Values) != len(second.Values) {
		t.Fatal("value count drift")
	}
	for key, value := range first.Values {
		if second.Values[key] != value {
			t.Fatalf("value drift for %s: %q vs %q", key, value, second.Values[key])
		}
	}
}

func TestDifferentSeedsDiverge(t *testing.T) {
	a, _ := Generate(context.Background(), "US", "seed-1")
	b, _ := Generate(context.Background(), "US", "seed-2")
	if a.Checksum == b.Checksum {
		t.Fatal("different seeds produced identical checksums")
	}
}

func TestGeneratedPostalMatchesRegionPattern(t *testing.T) {
	for _, format := range region.Catalog() {
		result, err := Generate(context.Background(), format.Code, "postal-check")
		if err != nil {
			t.Fatalf("generate %s: %v", format.Code, err)
		}
		got := result.Values[format.Postal.Key]
		if !regexp.MustCompile(format.Postal.Pattern).MatchString(got) {
			t.Fatalf("%s postal %q does not match %s", format.Code, got, format.Postal.Pattern)
		}
	}
}

func TestCanceledContextReturnsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := Generate(ctx, "DE", "cancel-me")
	if err != context.Canceled {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if !result.Cancelled {
		t.Fatal("result should be flagged canceled")
	}
}

func TestUnknownRegionErrors(t *testing.T) {
	if _, err := Generate(context.Background(), "ZZ", "x"); err == nil {
		t.Fatal("expected error for unknown region")
	}
}

func TestDefaultSeedApplied(t *testing.T) {
	explicit, _ := Generate(context.Background(), "CN", DefaultSeed)
	implicit, _ := Generate(context.Background(), "CN", "")
	if explicit.Checksum != implicit.Checksum {
		t.Fatal("empty seed should resolve to the deterministic default seed")
	}
}
