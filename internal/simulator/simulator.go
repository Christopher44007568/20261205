// Package simulator holds the in-process, thread-safe scenario switches used
// by the local demo. Every page state (empty / load error / no results /
// forbidden) is selected here; the frontend never fabricates these states.
package simulator

import (
	"sync"
	"time"
)

// Scenario is one of the five server-driven page states.
type Scenario string

const (
	ScenarioNormal    Scenario = "normal"     // 正常数据
	ScenarioEmpty     Scenario = "empty"      // 空数据
	ScenarioLoadError Scenario = "error"      // 加载失败
	ScenarioNoResults Scenario = "no-results" // 搜索无结果
	ScenarioForbidden Scenario = "forbidden"  // 无权限
)

// GuideMode controls the empty-state action-guide sample branch.
type GuideMode string

const (
	GuideModeNormal GuideMode = "normal" // 正常返回引导 + 内置空结果样例
	GuideModeEmpty  GuideMode = "empty"  // 引导样例源反馈空结果
	GuideModeError  GuideMode = "error"  // 引导样例源反馈错误
)

// ValidScenario reports whether s is a known scenario.
func ValidScenario(s Scenario) bool {
	switch s {
	case ScenarioNormal, ScenarioEmpty, ScenarioLoadError, ScenarioNoResults, ScenarioForbidden:
		return true
	default:
		return false
	}
}

// ValidGuideMode reports whether m is a known guide mode.
func ValidGuideMode(m GuideMode) bool {
	switch m {
	case GuideModeNormal, GuideModeEmpty, GuideModeError:
		return true
	default:
		return false
	}
}

// Snapshot is the JSON-serializable simulator state.
type Snapshot struct {
	Revision   int64             `json:"revision"`
	Scenarios  map[string]string `json:"scenarios"`
	GuideMode  string            `json:"guideMode"`
	UpdatedAt  time.Time         `json:"updatedAt"`
	LastChange string            `json:"lastChange"`
}

// Simulator is the single source of truth for injected scenarios.
type Simulator struct {
	mu         sync.RWMutex
	revision   int64
	scenarios  map[string]Scenario
	guideMode  GuideMode
	updatedAt  time.Time
	lastChange string
}

// New creates a simulator with every workspace in the normal scenario.
func New(workspaceIDs []string) *Simulator {
	s := &Simulator{
		revision:   1,
		scenarios:  make(map[string]Scenario, len(workspaceIDs)),
		guideMode:  GuideModeNormal,
		updatedAt:  time.Now(),
		lastChange: "初始化：全部工作区 normal，行动引导样例 normal",
	}
	for _, id := range workspaceIDs {
		s.scenarios[id] = ScenarioNormal
	}
	return s
}

// ScenarioFor returns the scenario for a workspace, defaulting to normal.
func (s *Simulator) ScenarioFor(workspaceID string) Scenario {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if sc, ok := s.scenarios[workspaceID]; ok {
		return sc
	}
	return ScenarioNormal
}

// GuideMode returns the current action-guide sample mode.
func (s *Simulator) GuideMode() GuideMode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.guideMode
}

// SetScenario changes one workspace or every workspace ("all").
func (s *Simulator) SetScenario(target string, sc Scenario, actor string) Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revision++
	if target == "all" || target == "" {
		for id := range s.scenarios {
			s.scenarios[id] = sc
		}
	} else if _, ok := s.scenarios[target]; ok {
		s.scenarios[target] = sc
	} else {
		s.scenarios[target] = sc
	}
	s.updatedAt = time.Now()
	s.lastChange = actor + " set scenario " + string(sc) + " for " + target
	return s.snapshotLocked()
}

// SetGuideMode changes the action-guide sample branch.
func (s *Simulator) SetGuideMode(mode GuideMode, actor string) Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revision++
	s.guideMode = mode
	s.updatedAt = time.Now()
	s.lastChange = actor + " set guide mode " + string(mode)
	return s.snapshotLocked()
}

// Reset restores the default scenario for every workspace and guide mode.
func (s *Simulator) Reset(actor string) Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revision++
	for id := range s.scenarios {
		s.scenarios[id] = ScenarioNormal
	}
	s.guideMode = GuideModeNormal
	s.updatedAt = time.Now()
	s.lastChange = actor + " reset simulator"
	return s.snapshotLocked()
}

// Snapshot returns a copy of the current state safe to serialize.
func (s *Simulator) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotLocked()
}

func (s *Simulator) snapshotLocked() Snapshot {
	scenarios := make(map[string]string, len(s.scenarios))
	for id, sc := range s.scenarios {
		scenarios[id] = string(sc)
	}
	return Snapshot{
		Revision:   s.revision,
		Scenarios:  scenarios,
		GuideMode:  string(s.guideMode),
		UpdatedAt:  s.updatedAt,
		LastChange: s.lastChange,
	}
}

// ScenarioCopy returns a plain map copy for handlers that build responses.
func (s *Simulator) ScenarioCopy() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]string, len(s.scenarios))
	for id, sc := range s.scenarios {
		out[id] = string(sc)
	}
	return out
}
