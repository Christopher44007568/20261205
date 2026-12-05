package orientation

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
)

//go:embed testdata/samples.json
var sampleFixtureFS embed.FS

// LoadSamples reads the deterministic controlled sample catalog. The same JSON
// file is consumed by the Node adapter test, so the oracle is shared across
// the Go service and the browser-side adapter.
func LoadSamples() ([]Sample, error) {
	raw, err := sampleFixtureFS.ReadFile("testdata/samples.json")
	if err != nil {
		return nil, fmt.Errorf("read sample fixture: %w", err)
	}
	var fixture sampleFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		return nil, fmt.Errorf("parse sample fixture: %w", err)
	}
	samples := fixture.Samples
	seen := make(map[string]bool, len(samples))
	for i := range samples {
		s := &samples[i]
		if s.ID == "" {
			return nil, fmt.Errorf("sample at index %d has empty id", i)
		}
		if seen[s.ID] {
			return nil, fmt.Errorf("duplicate sample id %q", s.ID)
		}
		seen[s.ID] = true
		s.InputVersion = InputVersionOf(s.Observation)
	}
	sort.SliceStable(samples, func(i, j int) bool { return samples[i].ID < samples[j].ID })
	return samples, nil
}

// MustLoadSamples panics if the embedded fixture cannot be loaded. It is used
// by tests and process startup where the fixture is compiled into the binary.
func MustLoadSamples() []Sample {
	samples, err := LoadSamples()
	if err != nil {
		panic(err)
	}
	return samples
}
