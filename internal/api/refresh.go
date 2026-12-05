package api

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"language-negotiation-sim/internal/negotiate"
)

const (
	JobRunning = "running"
	JobDone    = "done"
	JobFailed  = "failed"
)

// StepProgress is one background-refresh stage.
type StepProgress struct {
	Index   int    `json:"index"`
	Version string `json:"version"`
	Label   string `json:"label"`
	Status  string `json:"status"` // pending | running | done
	Message string `json:"message"`
}

// JobView is the JSON snapshot of a refresh job.
type JobView struct {
	ID        string             `json:"id"`
	Status    string             `json:"status"`
	Progress  int                `json:"progress"`
	Steps     []StepProgress     `json:"steps"`
	CreatedAt string             `json:"createdAt"`
	UpdatedAt string             `json:"updatedAt"`
	Results   []negotiate.Result `json:"results,omitempty"`
	Matrix    *ConflictMatrix    `json:"matrix,omitempty"`
	Error     *ErrorBody         `json:"error,omitempty"`
}

// Outcome is one version's condensed result for the side-by-side matrix.
type Outcome struct {
	Version          string   `json:"version"`
	VersionLabel     string   `json:"versionLabel"`
	Profile          string   `json:"profile"`
	Revision         string   `json:"revision"`
	Current          bool     `json:"current"`
	Selected         string   `json:"selected"`
	SelectedName     string   `json:"selectedName"`
	WinningCandidate string   `json:"winningCandidate"`
	WinningLevel     string   `json:"winningLevel"`
	TraceCount       int      `json:"traceCount"`
	HasReport        bool     `json:"hasReport"`
	Warnings         []string `json:"warnings"`
}

// PairDiff compares two version outcomes.
type PairDiff struct {
	A           string `json:"a"`
	B           string `json:"b"`
	LabelA      string `json:"labelA"`
	LabelB      string `json:"labelB"`
	SelectedA   string `json:"selectedA"`
	SelectedB   string `json:"selectedB"`
	Divergent   bool   `json:"divergent"`
	Kind        string `json:"kind"` // identical | level | selection
	Description string `json:"description"`
}

// ConflictMatrix is the verifiable side-by-side conflict report.
type ConflictMatrix struct {
	InputText          string     `json:"inputText"`
	Available          []string   `json:"available"`
	Outcomes           []Outcome  `json:"outcomes"`
	DistinctSelections []string   `json:"distinctSelections"`
	Conflict           bool       `json:"conflict"`
	Pairs              []PairDiff `json:"pairs"`
	Summary            string     `json:"summary"`
}

type refreshJob struct {
	mu   sync.Mutex
	view JobView
}

// RefreshManager runs version fan-out negotiations as background jobs.
type RefreshManager struct {
	engine *negotiate.Engine
	mu     sync.Mutex
	jobs   map[string]*refreshJob
	seq    uint64
}

// NewRefreshManager creates the job manager.
func NewRefreshManager(engine *negotiate.Engine) *RefreshManager {
	return &RefreshManager{engine: engine, jobs: map[string]*refreshJob{}}
}

// Start enqueues a background refresh for the four registered versions.
func (m *RefreshManager) Start(req negotiate.Request) string {
	id := fmt.Sprintf("refresh-%d", atomic.AddUint64(&m.seq, 1))
	now := time.Now().Format(time.RFC3339)
	steps := make([]StepProgress, 0, len(negotiate.SupportedVersions())+1)
	for i, version := range negotiate.SupportedVersions() {
		steps = append(steps, StepProgress{
			Index: i, Version: version, Label: negotiate.VersionLabel(version),
			Status: "pending", Message: "排队等待后台协商",
		})
	}
	steps = append(steps, StepProgress{
		Index: len(steps), Version: "conflict", Label: "冲突版本并列比对",
		Status: "pending", Message: "等待收集各版本结果",
	})
	j := &refreshJob{view: JobView{
		ID: id, Status: JobRunning, Progress: 2, Steps: steps,
		CreatedAt: now, UpdatedAt: now,
	}}
	m.mu.Lock()
	m.jobs[id] = j
	m.mu.Unlock()
	go m.run(id, req)
	return id
}

func (m *RefreshManager) job(id string) *refreshJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.jobs[id]
}

// Snapshot returns a locked copy of the job view.
func (m *RefreshManager) Snapshot(id string) (JobView, bool) {
	j := m.job(id)
	if j == nil {
		return JobView{}, false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	v := j.view
	v.Steps = append([]StepProgress(nil), j.view.Steps...)
	return v, true
}

func (j *refreshJob) mutate(fn func(*JobView)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	fn(&j.view)
	j.view.UpdatedAt = time.Now().Format(time.RFC3339)
}

func (m *RefreshManager) run(id string, req negotiate.Request) {
	j := m.job(id)
	if j == nil {
		return
	}
	results := make([]negotiate.Result, 0, 4)
	for i, version := range negotiate.SupportedVersions() {
		j.mutate(func(v *JobView) {
			v.Steps[i].Status = "running"
			v.Steps[i].Message = "Go 服务正在按 " + version + " 档案协商…"
			v.Progress = 5 + i*18
		})
		time.Sleep(160 * time.Millisecond)
		profileReq := req
		profileReq.Version = version
		profileReq.Override = ""
		res := m.engine.Negotiate(profileReq)
		results = append(results, res)
		j.mutate(func(v *JobView) {
			v.Steps[i].Status = "done"
			v.Steps[i].Message = "完成：选中 " + res.Selected
		})
	}
	last := len(negotiate.SupportedVersions())
	j.mutate(func(v *JobView) {
		v.Steps[last].Status = "running"
		v.Steps[last].Message = "正在并列比对冲突版本…"
		v.Progress = 82
	})
	time.Sleep(120 * time.Millisecond)
	matrix := BuildConflictMatrix(req, results)
	j.mutate(func(v *JobView) {
		v.Status = JobDone
		v.Progress = 100
		v.Steps[last].Status = "done"
		v.Steps[last].Message = matrix.Summary
		v.Results = results
		v.Matrix = matrix
	})
}

var versionInfoByID = func() map[string]negotiate.VersionInfo {
	m := map[string]negotiate.VersionInfo{}
	for _, v := range negotiate.Versions {
		m[v.ID] = v
	}
	return m
}()

// BuildConflictMatrix turns fan-out results into the side-by-side report.
func BuildConflictMatrix(req negotiate.Request, results []negotiate.Result) *ConflictMatrix {
	matrix := &ConflictMatrix{
		InputText: req.PreferencesText,
		Available: append([]string(nil), req.Available...),
		Outcomes:  make([]Outcome, 0, len(results)),
		Pairs:     []PairDiff{},
	}
	selectionSet := map[string]bool{}
	for _, res := range results {
		info := versionInfoByID[res.Version]
		out := Outcome{
			Version:      res.Version,
			VersionLabel: res.VersionLabel,
			Profile:      res.Profile,
			Revision:     info.Revision,
			Current:      info.Current,
			Selected:     res.Selected,
			SelectedName: res.SelectedName,
			TraceCount:   len(res.Trace),
			HasReport:    res.Report != nil,
			Warnings:     append([]string(nil), res.Warnings...),
		}
		for i := range res.Trace {
			step := res.Trace[i]
			if step.Selected && step.Matched {
				out.WinningCandidate = step.Candidate
				out.WinningLevel = step.Level
				break
			}
		}
		matrix.Outcomes = append(matrix.Outcomes, out)
		if res.Selected != "" {
			selectionSet[res.Selected] = true
		}
	}
	for tag := range selectionSet {
		matrix.DistinctSelections = append(matrix.DistinctSelections, tag)
	}
	sort.Strings(matrix.DistinctSelections)
	matrix.Conflict = len(matrix.DistinctSelections) > 1

	for i := 0; i < len(matrix.Outcomes); i++ {
		for k := i + 1; k < len(matrix.Outcomes); k++ {
			a, b := matrix.Outcomes[i], matrix.Outcomes[k]
			pd := PairDiff{
				A: a.Version, B: b.Version, LabelA: a.VersionLabel, LabelB: b.VersionLabel,
				SelectedA: a.Selected, SelectedB: b.Selected,
			}
			switch {
			case a.Selected != b.Selected:
				pd.Divergent = true
				pd.Kind = "selection"
				pd.Description = fmt.Sprintf("最终选择不同：%s → %s；%s → %s", a.Version, a.Selected, b.Version, b.Selected)
			case a.WinningLevel != b.WinningLevel || a.WinningCandidate != b.WinningCandidate:
				pd.Divergent = true
				pd.Kind = "level"
				pd.Description = fmt.Sprintf("同选 %s，但命中层级不同：%s/%s vs %s/%s", a.Selected, a.WinningLevel, a.WinningCandidate, b.WinningLevel, b.WinningCandidate)
			default:
				pd.Kind = "identical"
				pd.Description = fmt.Sprintf("两个版本协商结果一致：%s（%s）", a.Selected, a.WinningLevel)
			}
			matrix.Pairs = append(matrix.Pairs, pd)
		}
	}
	matrix.Summary = summarizeConflicts(matrix)
	return matrix
}

func summarizeConflicts(m *ConflictMatrix) string {
	if !m.Conflict {
		return fmt.Sprintf("四个版本结论一致，均选中 %s，无冲突版本", m.DistinctSelections[0])
	}
	return fmt.Sprintf("后台刷新完成：%d 个版本出现 %d 种并列结果（%s），冲突版本已并列可核查",
		len(m.Outcomes), len(m.DistinctSelections), joinTags(m.DistinctSelections))
}

func joinTags(tags []string) string {
	out := ""
	for i, t := range tags {
		if i > 0 {
			out += "、"
		}
		out += t
	}
	return out
}
