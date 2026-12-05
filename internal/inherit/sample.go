package inherit

import (
	"time"
)

// ScenarioSummary is the list entry for the scenario switcher.
type ScenarioSummary struct {
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Highlights  []string `json:"highlights"`
}

// ScenarioSummaries returns the switchable scenario catalogue.
func ScenarioSummaries() []ScenarioSummary {
	catalog := ScenarioCatalog()
	out := make([]ScenarioSummary, 0, len(catalog))
	for _, sc := range catalog {
		out = append(out, ScenarioSummary{
			Name: sc.Name, Title: sc.Title, Description: sc.Description, Highlights: sc.Highlights,
		})
	}
	return out
}

// SampleOptions controls a deterministic test-endpoint report.
type SampleOptions struct {
	Now               time.Time             `json:"now,omitempty"`
	Resolutions       map[string]Resolution `json:"resolutions,omitempty"`
	SimulateMigration bool                  `json:"simulate_migration"`
	InjectFailures    []string              `json:"inject_failures,omitempty"`
}

// BuildSampleReport builds the conventional contract report for a named
// scenario without touching local state. It is the Go test endpoint's core.
func BuildSampleReport(name string, opts SampleOptions) (*Report, *APIError) {
	sc, ok := ScenarioByName(name)
	if !ok {
		return nil, apiError(400, "unknown_scenario", "未知场景: "+name, false,
			map[string]any{"scenarios": scenarioNames()})
	}
	now := sc.Now
	if !opts.Now.IsZero() {
		now = opts.Now
	}
	confirmations := opts.Resolutions
	if confirmations == nil {
		confirmations = map[string]Resolution{}
	}

	var migration *MigrationResult
	if sc.SimulateMig || opts.SimulateMigration {
		inject := append([]string{}, sc.InjectFail...)
		if len(opts.InjectFailures) > 0 {
			inject = append([]string{}, opts.InjectFailures...)
		}
		migration = ExecuteMigration(sc.Legacy, inject, now, "sample-task-"+sc.Name, 1)
		migration.Simulated = true
	}

	report := BuildReport(BuildInput{
		Scenario:      sc.Name,
		Now:           now,
		Deterministic: true,
		StoreVersion:  1,
		Sources:       sc.Sources,
		Legacy:        sc.Legacy,
		Confirmations: confirmations,
		Migration:     migration,
		IncludeDocs:   true,
	})
	report.ScenarioTitle = sc.Title
	report.ScenarioDesc = sc.Description
	report.Highlights = append([]string{}, sc.Highlights...)
	return report, nil
}

// SampleContract is the static contract descriptor served alongside samples.
type SampleContract struct {
	Contract      string            `json:"contract"`
	ContractRev   string            `json:"contract_rev"`
	Endpoint      string            `json:"endpoint"`
	ScenarioParam string            `json:"scenario_param"`
	Scenarios     []ScenarioSummary `json:"scenarios"`
	Fields        map[string]string `json:"fields"`
	SourceIDs     []string          `json:"source_ids"`
	ConflictKinds []string          `json:"conflict_kinds"`
	IssueKinds    []string          `json:"issue_kinds"`
}

// SampleContractPayload returns the descriptor for GET /sample (no scenario).
func SampleContractPayload() SampleContract {
	return SampleContract{
		Contract:      ContractName,
		ContractRev:   ContractRev,
		Endpoint:      "/api/v1/inherit/sample?scenario=" + "<name>",
		ScenarioParam: "scenario",
		Scenarios:     ScenarioSummaries(),
		Fields:        ContractFieldDocs,
		SourceIDs:     []string{SourceAnonymousSession, SourceDeviceRegion, SourceAccount},
		ConflictKinds: []string{IssueVariant, IssueMismatch},
		IssueKinds:    []string{IssueInvalidCode, IssueExpired, IssueMigration},
	}
}
