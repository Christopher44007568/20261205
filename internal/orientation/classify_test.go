package orientation_test

import (
	"strings"
	"testing"

	"orientation-demo/internal/orientation"
)

func sampleByID(t *testing.T, samples []orientation.Sample, id string) orientation.Sample {
	t.Helper()
	for _, sample := range samples {
		if sample.ID == id {
			return sample
		}
	}
	t.Fatalf("sample %q not found", id)
	return orientation.Sample{}
}

// TestFixtureSamplesMatchClassifier ensures the shared JSON oracle (consumed by
// both Go tests and the Node adapter test) agrees with the Go classifier.
func TestFixtureSamplesMatchClassifier(t *testing.T) {
	samples, err := orientation.LoadSamples()
	if err != nil {
		t.Fatalf("LoadSamples: %v", err)
	}
	if len(samples) != 8 {
		t.Fatalf("sample count = %d, want 8", len(samples))
	}
	for _, sample := range samples {
		decision := orientation.Classify(sample.Observation)
		expected := sample.Expected
		if decision.Direction != expected.Direction {
			t.Errorf("%s: direction = %q, want %q", sample.ID, decision.Direction, expected.Direction)
		}
		if decision.Source != expected.Source {
			t.Errorf("%s: source = %q, want %q", sample.ID, decision.Source, expected.Source)
		}
		if decision.SourceReason != expected.SourceReason {
			t.Errorf("%s: sourceReason = %q, want %q", sample.ID, decision.SourceReason, expected.SourceReason)
		}
		if decision.Layout.Mode != expected.LayoutMode {
			t.Errorf("%s: layoutMode = %q, want %q", sample.ID, decision.Layout.Mode, expected.LayoutMode)
		}
		if decision.Layout.Trigger != expected.RemeasureTrigger {
			t.Errorf("%s: remeasureTrigger = %q, want %q", sample.ID, decision.Layout.Trigger, expected.RemeasureTrigger)
		}
		if decision.SourceLabel == "" || !strings.Contains(decision.SourceLabel, "方向来源") {
			t.Errorf("%s: sourceLabel missing provenance text: %q", sample.ID, decision.SourceLabel)
		}
		if version := orientation.InputVersionOf(sample.Observation); version != sample.InputVersion {
			t.Errorf("%s: inputVersion mismatch: fixture=%s recomputed=%s", sample.ID, sample.InputVersion, version)
		}
	}
}

func TestClassifyPolicy(t *testing.T) {
	tests := []struct {
		name        string
		obs         orientation.Observation
		direction   orientation.Direction
		source      orientation.Source
		reason      orientation.FallbackReason
		layoutMode  orientation.LayoutMode
		labelSubstr string
	}{
		{
			name: "api portrait authoritative",
			obs: orientation.Observation{
				APISupported: true, Orientation: orientation.OrientationState{Type: "portrait-primary", Angle: 0},
				Viewport: orientation.Viewport{Width: 390, Height: 844},
			},
			direction: orientation.DirectionPortrait, source: orientation.SourceOrientationAPI,
			layoutMode: orientation.LayoutPortraitStack, labelSubstr: "Screen Orientation API",
		},
		{
			name: "api landscape secondary",
			obs: orientation.Observation{
				APISupported: true, Orientation: orientation.OrientationState{Type: "landscape-secondary", Angle: 270},
				Viewport: orientation.Viewport{Width: 844, Height: 390}, SizeChanged: true,
			},
			direction: orientation.DirectionLandscape, source: orientation.SourceOrientationAPI,
			layoutMode: orientation.LayoutLandscapeSplit, labelSubstr: "Screen Orientation API",
		},
		{
			name: "api unsupported portrait uses size candidate",
			obs: orientation.Observation{
				APISupported: false, Viewport: orientation.Viewport{Width: 390, Height: 844}, SizeChanged: true,
			},
			direction: orientation.DirectionPortrait, source: orientation.SourceSizeFallback,
			reason: orientation.ReasonAPIUnsupported, layoutMode: orientation.LayoutPortraitStack,
			labelSubstr: "不支持方向 API",
		},
		{
			name: "api unsupported landscape uses size candidate",
			obs: orientation.Observation{
				APISupported: false, Viewport: orientation.Viewport{Width: 1024, Height: 768}, SizeChanged: true,
			},
			direction: orientation.DirectionLandscape, source: orientation.SourceSizeFallback,
			reason: orientation.ReasonAPIUnsupported, layoutMode: orientation.LayoutLandscapeSplit,
			labelSubstr: "不支持方向 API",
		},
		{
			name: "rotation lock ignores stale api direction and uses size",
			obs: orientation.Observation{
				APISupported: true, Locked: true,
				Orientation: orientation.OrientationState{Type: "portrait-primary", Angle: 0},
				Viewport:    orientation.Viewport{Width: 844, Height: 390}, SizeChanged: true,
			},
			direction: orientation.DirectionLandscape, source: orientation.SourceSizeFallback,
			reason: orientation.ReasonRotationLocked, layoutMode: orientation.LayoutLandscapeSplit,
			labelSubstr: "旋转锁定",
		},
		{
			name: "api present but no type falls back to size change",
			obs: orientation.Observation{
				APISupported: true, Orientation: orientation.OrientationState{Type: ""},
				Viewport: orientation.Viewport{Width: 1200, Height: 800},
			},
			direction: orientation.DirectionLandscape, source: orientation.SourceSizeFallback,
			reason: orientation.ReasonSizeChange, layoutMode: orientation.LayoutLandscapeSplit,
			labelSubstr: "尺寸变化候选",
		},
		{
			name: "square viewport deterministically stacks portrait",
			obs: orientation.Observation{
				APISupported: false, Viewport: orientation.Viewport{Width: 500, Height: 500},
			},
			direction: orientation.DirectionPortrait, source: orientation.SourceSizeFallback,
			reason: orientation.ReasonAPIUnsupported, layoutMode: orientation.LayoutPortraitStack,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			decision := orientation.Classify(tc.obs)
			if decision.Direction != tc.direction {
				t.Errorf("Direction = %q, want %q", decision.Direction, tc.direction)
			}
			if decision.Source != tc.source {
				t.Errorf("Source = %q, want %q", decision.Source, tc.source)
			}
			if decision.SourceReason != tc.reason {
				t.Errorf("SourceReason = %q, want %q", decision.SourceReason, tc.reason)
			}
			if decision.Layout.Mode != tc.layoutMode {
				t.Errorf("Layout.Mode = %q, want %q", decision.Layout.Mode, tc.layoutMode)
			}
			if !decision.Layout.Remeasure {
				t.Error("Layout.Remeasure must always be true for an orientation response")
			}
			if tc.labelSubstr != "" && !strings.Contains(decision.SourceLabel, tc.labelSubstr) {
				t.Errorf("SourceLabel %q does not contain %q", decision.SourceLabel, tc.labelSubstr)
			}
		})
	}
}

func TestValidateObservationCarriesLocation(t *testing.T) {
	err := orientation.ValidateObservation(orientation.Observation{
		Viewport: orientation.Viewport{Width: 0, Height: 844},
	})
	if err == nil {
		t.Fatal("expected validation error for zero width")
	}
	fieldErr, ok := err.(*orientation.FieldError)
	if !ok {
		t.Fatalf("error type = %T, want *FieldError", err)
	}
	if fieldErr.Code != "INVALID_VIEWPORT" || fieldErr.Field == "" {
		t.Errorf("unexpected field error: %+v", fieldErr)
	}
	if !strings.Contains(fieldErr.Location, "classify.go") {
		t.Errorf("error location %q should point at classify.go", fieldErr.Location)
	}

	if err := orientation.ValidateObservation(orientation.Observation{
		APISupported: true,
		Orientation:  orientation.OrientationState{Type: "totally-bogus"},
		Viewport:     orientation.Viewport{Width: 100, Height: 100},
	}); err == nil {
		t.Error("expected unknown orientation type error")
	}

	if err := orientation.ValidateObservation(orientation.Observation{
		Viewport: orientation.Viewport{Width: 390, Height: 844},
	}); err != nil {
		t.Errorf("valid observation rejected: %v", err)
	}
}

func TestInputVersionDeterministic(t *testing.T) {
	obs := orientation.Observation{Viewport: orientation.Viewport{Width: 390, Height: 844}}
	first := orientation.InputVersionOf(obs)
	second := orientation.InputVersionOf(obs)
	if first != second {
		t.Fatal("identical inputs must hash to the same input version")
	}
	if !strings.HasPrefix(first, "sha256:") || len(first) != len("sha256:")+64 {
		t.Fatalf("input version has unexpected format: %q", first)
	}
	other := orientation.InputVersionOf(orientation.Observation{Viewport: orientation.Viewport{Width: 844, Height: 390}})
	if first == other {
		t.Fatal("different inputs must produce different input versions")
	}
}
