package service

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"linkedscroll/internal/mapping"
	"linkedscroll/internal/model"
)

// SearchHit is one matching block.
type SearchHit struct {
	DocID   string `json:"docId"`
	BlockID string `json:"blockId"`
	Kind    string `json:"kind"`
	Snippet string `json:"snippet"`
}

// SearchResult is delivered for a still-current search request.
type SearchResult struct {
	RequestID string      `json:"requestId"`
	Epoch     int64       `json:"epoch"`
	Side      model.Side  `json:"side"`
	Query     string      `json:"query"`
	Hits      []SearchHit `json:"hits"`
	Delivered bool        `json:"delivered"`
}

type searchJob struct {
	requestID string
	epoch     int64
	side      model.Side
	query     string
	delay     func()
	cancel    context.CancelFunc
	done      chan struct{}
}

// Session holds all state for one browser client. Sessions never share
// mutable state, which gives request-scoped concurrent isolation.
type Session struct {
	mu sync.Mutex

	id       string
	docs     map[string]*model.Document
	leftID   string
	rightID  string
	strategy model.Strategy
	paused   bool

	collapsedLeft  map[string]bool
	collapsedRight map[string]bool

	table      *model.Table
	epoch      int64
	trace      *traceLog
	now        clock
	activeJob  *searchJob
	lastResult *SearchResult
}

func newSession(id string, docs map[string]*model.Document, leftID, rightID string, now clock) *Session {
	session := &Session{
		id:             id,
		docs:           docs,
		leftID:         leftID,
		rightID:        rightID,
		strategy:       model.StrategyChapter,
		collapsedLeft:  map[string]bool{},
		collapsedRight: map[string]bool{},
		trace:          newTraceLog(),
		now:            now,
	}
	session.epoch = 1
	session.rebuildLocked()
	session.trace.append(TraceEvent{
		Type: EventSessionCreated, Epoch: session.epoch,
		Summary: fmt.Sprintf("session %s created with %s / %s", id, leftID, rightID),
		From:    leftID, To: rightID,
	})
	return session
}

// ID returns the session identifier.
func (s *Session) ID() string { return s.id }

func (s *Session) snapshotLocked() SessionView {
	return SessionView{
		ID:             s.id,
		LeftDocID:      s.leftID,
		RightDocID:     s.rightID,
		Strategy:       s.strategy,
		Paused:         s.paused,
		Epoch:          s.epoch,
		CollapsedLeft:  sortedKeys(s.collapsedLeft),
		CollapsedRight: sortedKeys(s.collapsedRight),
		Table:          s.table,
	}
}

// Snapshot returns a point-in-time, value-copied view of the session.
func (s *Session) Snapshot() SessionView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

// SessionView is the JSON-serializable session state.
type SessionView struct {
	ID             string         `json:"id"`
	LeftDocID      string         `json:"leftDocId"`
	RightDocID     string         `json:"rightDocId"`
	Strategy       model.Strategy `json:"strategy"`
	Paused         bool           `json:"paused"`
	Epoch          int64          `json:"epoch"`
	CollapsedLeft  []string       `json:"collapsedLeft"`
	CollapsedRight []string       `json:"collapsedRight"`
	Table          *model.Table   `json:"table"`
}

func (s *Session) docFor(side model.Side) *model.Document {
	if side == model.Left {
		return s.docs[s.leftID]
	}
	return s.docs[s.rightID]
}

func (s *Session) collapsedFor(side model.Side) map[string]bool {
	if side == model.Left {
		return s.collapsedLeft
	}
	return s.collapsedRight
}

func (s *Session) rebuildLocked() {
	s.table = mapping.Build(s.docFor(model.Left), s.docFor(model.Right),
		s.strategy, s.collapsedLeft, s.collapsedRight)
}

// bumpEpoch invalidates all in-flight work tied to the previous condition.
func (s *Session) bumpEpoch(kind, detail string) Boundary {
	previous := s.epoch
	s.epoch++
	boundary := Boundary{
		Kind:         kind,
		StaleEpoch:   previous,
		CurrentEpoch: s.epoch,
		ChangedAt:    s.now().Format("2006-01-02T15:04:05.000000000Z07:00"),
		Detail:       detail,
	}
	if s.activeJob != nil {
		job := s.activeJob
		job.cancel()
		s.activeJob = nil
		s.trace.append(TraceEvent{
			Type: EventSearchCanceled, Epoch: s.epoch, RequestID: job.requestID,
			Summary: fmt.Sprintf("search %s canceled by %s", job.requestID, kind),
			Reason:  SkipRequestCanceled, Boundary: &boundary,
		})
	}
	return boundary
}

// SetStrategy switches the sync strategy and rebuilds the mapping table.
func (s *Session) SetStrategy(strategy model.Strategy) (SessionView, error) {
	if !strategy.Valid() {
		return SessionView{}, fmt.Errorf("unknown strategy %q", strategy)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if strategy == s.strategy {
		return s.snapshotLocked(), nil
	}
	previous := s.strategy
	boundary := s.bumpEpoch("strategy-switch", string(strategy))
	s.strategy = strategy
	s.rebuildLocked()
	s.trace.append(TraceEvent{
		Type: EventStrategySwitched, Epoch: s.epoch,
		Summary: fmt.Sprintf("strategy %s -> %s, mapping rebuilt", previous, strategy),
		From:    previous, To: strategy, Boundary: &boundary,
	})
	s.trace.append(TraceEvent{
		Type: EventMappingRebuilt, Epoch: s.epoch,
		Summary: fmt.Sprintf("%d left anchors, %d right anchors, %d pairs",
			len(s.table.LeftAnchors), len(s.table.RightAnchors), len(s.table.Pairs)),
	})
	return s.snapshotLocked(), nil
}

// SetObject replaces the document shown on one pane, cancelling in-flight work.
func (s *Session) SetObject(side model.Side, docID string) (SessionView, error) {
	if !side.Valid() {
		return SessionView{}, fmt.Errorf("unknown side %q", side)
	}
	if _, ok := s.docs[docID]; !ok {
		return SessionView{}, fmt.Errorf("unknown document %q", docID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.leftID
	if side == model.Right {
		previous = s.rightID
	}
	if previous == docID {
		return s.snapshotLocked(), nil
	}
	boundary := s.bumpEpoch("object-switch", string(side)+":"+docID)
	if side == model.Left {
		s.leftID = docID
		s.collapsedLeft = map[string]bool{}
	} else {
		s.rightID = docID
		s.collapsedRight = map[string]bool{}
	}
	s.rebuildLocked()
	s.trace.append(TraceEvent{
		Type: EventObjectSwitched, Epoch: s.epoch,
		Summary: fmt.Sprintf("%s document %s -> %s", side, previous, docID),
		From:    previous, To: docID, Boundary: &boundary,
	})
	return s.snapshotLocked(), nil
}

// SetPaused freezes linked scrolling; the other pane keeps its own position.
func (s *Session) SetPaused(paused bool) SessionView {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.paused == paused {
		return s.snapshotLocked()
	}
	s.paused = paused
	eventType := EventLinkResumed
	summary := "linked scrolling resumed"
	if paused {
		eventType = EventLinkPaused
		summary = "linked scrolling paused; other pane holds its position"
	}
	s.trace.append(TraceEvent{Type: eventType, Epoch: s.epoch, Summary: summary,
		Reason: map[bool]string{true: SkipPaused, false: ""}[paused]})
	return s.snapshotLocked()
}

// SetCollapsed marks or unmarks a block as collapsed and rebuilds the table.
func (s *Session) SetCollapsed(side model.Side, blockID string, collapsed bool) (SessionView, error) {
	if !side.Valid() {
		return SessionView{}, fmt.Errorf("unknown side %q", side)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	target := s.collapsedFor(side)
	doc := s.docFor(side)
	if !blockExists(doc, blockID) {
		return SessionView{}, fmt.Errorf("block %q not found on %s", blockID, side)
	}
	boundary := s.bumpEpoch("collapse-change", string(side)+":"+blockID)
	if collapsed {
		target[blockID] = true
	} else {
		delete(target, blockID)
	}
	s.rebuildLocked()
	s.trace.append(TraceEvent{
		Type: EventCollapseChanged, Epoch: s.epoch,
		Summary: fmt.Sprintf("%s block %s collapsed=%v; fallback target is nearest common node", side, blockID, collapsed),
		From:    !collapsed, To: collapsed, Boundary: &boundary,
	})
	return s.snapshotLocked(), nil
}

func blockExists(doc *model.Document, blockID string) bool {
	var walk func(blocks []*model.Block) bool
	walk = func(blocks []*model.Block) bool {
		for _, block := range blocks {
			if block.ID == blockID {
				return true
			}
			if walk(block.Children) {
				return true
			}
		}
		return false
	}
	return walk(doc.Blocks)
}

// MapOffset resolves a scroll event. While paused the request is skipped and
// the reason is recorded instead of producing a target position.
func (s *Session) MapOffset(side model.Side, offset float64) (mapping.Position, *TraceEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.paused {
		event := s.trace.append(TraceEvent{
			Type: EventSyncSkipped, Epoch: s.epoch,
			Summary: fmt.Sprintf("scroll from %s ignored while linkage is paused", side),
			Reason:  SkipPaused, From: offset,
		})
		return mapping.Position{Side: side.Other(), Fallback: true, Reason: SkipPaused}, &event
	}
	position := mapping.MapOffset(s.table, side, offset)
	eventType := EventJumpResolved
	reason := position.Reason
	if position.Fallback {
		if reason == "" {
			reason = SkipNearestCommonFallback
		}
		s.trace.append(TraceEvent{
			Type: EventSyncSkipped, Epoch: s.epoch,
			Summary: fmt.Sprintf("offset %.0f on %s fell back (%s)", offset, side, reason),
			Reason:  reason, From: offset, To: position.BlockID,
		})
	}
	s.trace.append(TraceEvent{
		Type: eventType, Epoch: s.epoch,
		Summary: fmt.Sprintf("offset %.0f on %s -> block %s on %s", offset, side, position.BlockID, position.Side),
		Reason:  reason, From: offset, To: position.Offset,
	})
	return position, nil
}

// ResolveJump maps an explicit jump (search hit, TOC click) to a visible node.
func (s *Session) ResolveJump(side model.Side, blockID string) mapping.Position {
	s.mu.Lock()
	defer s.mu.Unlock()
	position := mapping.ResolveBlock(s.table, side, blockID)
	if position.Fallback {
		s.trace.append(TraceEvent{
			Type: EventSyncSkipped, Epoch: s.epoch, RequestID: blockID,
			Summary: fmt.Sprintf("jump to %s used fallback %s", blockID, position.Reason),
			Reason:  position.Reason, From: blockID, To: position.BlockID,
		})
	}
	s.trace.append(TraceEvent{
		Type: EventJumpResolved, Epoch: s.epoch, RequestID: blockID,
		Summary: fmt.Sprintf("jump %s on %s -> %s on %s", blockID, side, position.BlockID, position.Side),
		Reason:  position.Reason,
	})
	return position
}

// ResolveFootnote follows a footnote reference through the active mapping.
func (s *Session) ResolveFootnote(side model.Side, blockID string) (mapping.Position, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	note, err := findBlock(s.docFor(side), blockID)
	if err != nil {
		return mapping.Position{}, err
	}
	if note.Kind != model.KindFootnote {
		return mapping.Position{}, fmt.Errorf("block %s is not a footnote", blockID)
	}
	position := mapping.ResolveBlock(s.table, side, blockID)
	s.trace.append(TraceEvent{
		Type: EventFootnoteResolved, Epoch: s.epoch, RequestID: blockID,
		Summary: fmt.Sprintf("footnote %s -> %s on %s (refs: %s)", blockID, position.BlockID, position.Side,
			strings.Join(note.Refs, ",")),
		Reason: position.Reason,
	})
	return position, nil
}

func findBlock(doc *model.Document, blockID string) (*model.Block, error) {
	var found *model.Block
	var walk func(blocks []*model.Block) bool
	walk = func(blocks []*model.Block) bool {
		for _, block := range blocks {
			if block.ID == blockID {
				found = block
				return true
			}
			if walk(block.Children) {
				return true
			}
		}
		return false
	}
	if !walk(doc.Blocks) {
		return nil, fmt.Errorf("block %q not found", blockID)
	}
	return found, nil
}
