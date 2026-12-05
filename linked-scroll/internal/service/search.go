package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"linkedscroll/internal/model"
)

// SearchStart is the response to a new search request.
type SearchStart struct {
	RequestID string   `json:"requestId"`
	Epoch     int64    `json:"epoch"`
	Boundary  Boundary `json:"boundary"`
	Async     bool     `json:"async"`
}

// SearchOutcome reports how a finished search was handled.
type SearchOutcome struct {
	Status   string        `json:"status"` // delivered | late | canceled
	Result   *SearchResult `json:"result,omitempty"`
	Boundary *Boundary     `json:"boundary,omitempty"`
	Event    TraceEvent    `json:"event"`
}

// StartSearch launches a request-scoped search. A simulated delay makes the
// cancellation and late-result paths observable in local testing. Any previous
// in-flight search is canceled first and its boundary is recorded.
func (s *Session) StartSearch(requestID string, side model.Side, query string,
	delay time.Duration) (SearchStart, error) {
	if !side.Valid() {
		return SearchStart{}, fmt.Errorf("unknown side %q", side)
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return SearchStart{}, fmt.Errorf("query must not be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	boundary := s.bumpEpoch("search-start", string(side)+":"+query)
	ctx, cancel := context.WithCancel(context.Background())
	job := &searchJob{
		requestID: requestID,
		epoch:     s.epoch,
		side:      side,
		query:     query,
		cancel:    cancel,
		done:      make(chan struct{}),
	}
	s.activeJob = job

	s.trace.append(TraceEvent{
		Type: EventSearchStarted, Epoch: s.epoch, RequestID: requestID,
		Summary: fmt.Sprintf("search %q on %s started at epoch %d", query, side, s.epoch),
		From:    query, Boundary: &boundary,
	})

	go s.runSearch(ctx, job, delay)
	return SearchStart{RequestID: requestID, Epoch: job.epoch, Boundary: boundary, Async: true}, nil
}

func (s *Session) runSearch(ctx context.Context, job *searchJob, delay time.Duration) {
	defer close(job.done)
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		s.finishSearch(job, nil, true)
		return
	case <-timer.C:
	}

	hits := s.collectHits(job.side, job.query)
	s.finishSearch(job, hits, false)
}

func (s *Session) collectHits(side model.Side, query string) []SearchHit {
	s.mu.Lock()
	target := s.docFor(side)
	s.mu.Unlock()

	needle := strings.ToLower(query)
	var hits []SearchHit
	var walk func(blocks []*model.Block)
	walk = func(blocks []*model.Block) {
		for _, block := range blocks {
			haystack := strings.ToLower(block.Text + " " + block.Title)
			if strings.Contains(haystack, needle) {
				hits = append(hits, SearchHit{
					DocID:   target.ID,
					BlockID: block.ID,
					Kind:    block.Kind,
					Snippet: snippet(block.Text, query),
				})
			}
			walk(block.Children)
		}
	}
	walk(target.Blocks)
	return hits
}

func snippet(text, query string) string {
	if text == "" {
		return query
	}
	index := strings.Index(strings.ToLower(text), strings.ToLower(query))
	if index < 0 {
		if len(text) > 48 {
			return text[:48] + "…"
		}
		return text
	}
	start := index - 12
	if start < 0 {
		start = 0
	}
	end := index + len(query) + 24
	if end > len(text) {
		end = len(text)
	}
	return text[start:end]
}

// finishSearch is the single gate where background work re-enters session
// state. The epoch check locates the dependency boundary for late results.
func (s *Session) finishSearch(job *searchJob, hits []SearchHit, canceled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	currentEpoch := s.epoch
	switch {
	case canceled:
		boundary := Boundary{
			Kind:         "search-canceled",
			StaleEpoch:   job.epoch,
			CurrentEpoch: currentEpoch,
			ChangedAt:    s.now().Format("2006-01-02T15:04:05.000000000Z07:00"),
			Detail:       "result discarded: request was canceled before completion",
		}
		s.trace.append(TraceEvent{
			Type: EventSearchLate, Epoch: currentEpoch, RequestID: job.requestID,
			Summary: fmt.Sprintf("late result for %s blocked at dependency boundary", job.requestID),
			Reason:  SkipRequestCanceled, Boundary: &boundary,
		})
	case job.epoch < currentEpoch:
		boundary := Boundary{
			Kind:         "epoch-advanced",
			StaleEpoch:   job.epoch,
			CurrentEpoch: currentEpoch,
			ChangedAt:    s.now().Format("2006-01-02T15:04:05.000000000Z07:00"),
			Detail:       "result discarded: conditions changed after the request started",
		}
		s.trace.append(TraceEvent{
			Type: EventSearchLate, Epoch: currentEpoch, RequestID: job.requestID,
			Summary: fmt.Sprintf("late result epoch %d < current epoch %d", job.epoch, currentEpoch),
			Reason:  SkipStaleEpoch, Boundary: &boundary,
		})
	default:
		result := &SearchResult{
			RequestID: job.requestID, Epoch: job.epoch, Side: job.side,
			Query: job.query, Hits: hits, Delivered: true,
		}
		s.lastResult = result
		if s.activeJob != nil && s.activeJob.requestID == job.requestID {
			s.activeJob = nil
		}
		s.trace.append(TraceEvent{
			Type: EventSearchDelivered, Epoch: currentEpoch, RequestID: job.requestID,
			Summary: fmt.Sprintf("search %q delivered %d hit(s)", job.query, len(hits)),
			To:      len(hits),
		})
	}
}

// WaitForSearch blocks until the active (or a specific) search completes and
// returns how it was classified. It exists primarily for deterministic tests.
func (s *Session) WaitForSearch(requestID string) SearchOutcome {
	s.mu.Lock()
	job := s.activeJob
	s.mu.Unlock()
	if job != nil && (requestID == "" || job.requestID == requestID) {
		<-job.done
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	var terminal *TraceEvent
	for _, event := range s.trace.events {
		if event.RequestID != requestID {
			continue
		}
		switch event.Type {
		case EventSearchDelivered, EventSearchLate, EventSearchCanceled:
			eventCopy := event
			terminal = &eventCopy
		}
	}
	if terminal == nil {
		return SearchOutcome{Status: "unknown", Event: TraceEvent{RequestID: requestID}}
	}
	switch terminal.Type {
	case EventSearchDelivered:
		return SearchOutcome{Status: "delivered", Result: s.lastResult, Event: *terminal}
	default:
		return SearchOutcome{Status: "late", Boundary: terminal.Boundary, Event: *terminal}
	}
}

// ActiveSearch reports the request id currently running, if any.
func (s *Session) ActiveSearch() (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeJob == nil {
		return "", false
	}
	return s.activeJob.requestID, true
}

// LastResult returns the most recently delivered search result.
func (s *Session) LastResult() *SearchResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastResult
}
