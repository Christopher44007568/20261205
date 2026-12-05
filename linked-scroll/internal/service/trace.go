package service

import (
	"sync"
	"time"
)

// Trace event types. Every meaningful controller decision is recorded so the
// UI can explain why the other pane moved (or did not move).
const (
	EventSessionCreated   = "session.created"
	EventStrategySwitched = "strategy.switched"
	EventObjectSwitched   = "object.switched"
	EventConditionChanged = "condition.changed"
	EventMappingRebuilt   = "mapping.rebuilt"
	EventSyncSkipped      = "sync.skipped"
	EventSearchStarted    = "search.started"
	EventSearchCanceled   = "search.canceled"
	EventSearchLate       = "search.late"
	EventSearchDelivered  = "search.delivered"
	EventJumpResolved     = "jump.resolved"
	EventFootnoteResolved = "footnote.resolved"
	EventCollapseChanged  = "collapse.changed"
	EventLinkPaused       = "link.paused"
	EventLinkResumed      = "link.resumed"
)

// Standard skip reasons. These are stable identifiers consumed by the UI.
const (
	SkipPaused                = "link-paused"
	SkipNoCounterpart         = "no-counterpart"
	SkipNoCounterpartChapter  = "no-counterpart-chapter"
	SkipNearestCommonFallback = "nearest-common-fallback"
	SkipSourceCollapsed       = "source-block-collapsed"
	SkipTargetCollapsed       = "target-block-collapsed"
	SkipClampTop              = "clamp-to-top"
	SkipClampBottom           = "clamp-to-bottom"
	SkipStaleEpoch            = "stale-epoch"
	SkipRequestCanceled       = "request-canceled"
	SkipEmptyDocument         = "empty-document"
)

// Boundary describes the dependency edge a late result must cross. A result
// produced under Epoch is only valid when the session is still at Epoch.
type Boundary struct {
	Kind         string `json:"kind"`
	StaleEpoch   int64  `json:"staleEpoch"`
	CurrentEpoch int64  `json:"currentEpoch"`
	ChangedAt    string `json:"changedAt"`
	Detail       string `json:"detail,omitempty"`
}

// TraceEvent is one append-only audit entry for a session.
type TraceEvent struct {
	Seq       int64       `json:"seq"`
	Time      string      `json:"time"`
	Type      string      `json:"type"`
	Epoch     int64       `json:"epoch"`
	RequestID string      `json:"requestId,omitempty"`
	Summary   string      `json:"summary"`
	Reason    string      `json:"reason,omitempty"`
	From      interface{} `json:"from,omitempty"`
	To        interface{} `json:"to,omitempty"`
	Boundary  *Boundary   `json:"boundary,omitempty"`
}

type traceLog struct {
	mu     sync.Mutex
	events []TraceEvent
	seq    int64
}

func newTraceLog() *traceLog {
	return &traceLog{events: make([]TraceEvent, 0, 64)}
}

func (log *traceLog) append(event TraceEvent) TraceEvent {
	log.mu.Lock()
	defer log.mu.Unlock()
	log.seq++
	event.Seq = log.seq
	if event.Time == "" {
		event.Time = time.Now().UTC().Format(time.RFC3339Nano)
	}
	log.events = append(log.events, event)
	const maxEvents = 500
	if len(log.events) > maxEvents {
		log.events = log.events[len(log.events)-maxEvents:]
	}
	return event
}

func (log *traceLog) list() []TraceEvent {
	log.mu.Lock()
	defer log.mu.Unlock()
	out := make([]TraceEvent, len(log.events))
	copy(out, log.events)
	return out
}

// clock allows tests to control timestamps.
type clock func() time.Time

func defaultClock() time.Time { return time.Now().UTC() }
