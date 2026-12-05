package service

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// sequenceKey identifies the (document, version, date) bucket whose counter
// must stay stable even if the user later changes language or document type.
func sequenceKey(documentID, version, date string) string {
	return strings.Join([]string{documentID, version, date}, "|")
}

// Store is the in-memory state for one running service. All state is guarded
// by a single mutex because the demo workload is tiny; correctness first.
type Store struct {
	mu sync.Mutex

	scenarios   map[string]*Scenario
	active      string
	documents   map[string]map[string]*Document // scenarioID -> docID -> doc
	records     map[string][]Record             // scenarioID -> immutable records
	sequences   map[string]map[string]int       // scenarioID -> key -> counter
	fileNames   map[string]map[string]string    // scenarioID -> fileName -> recordID
	recordCount int
}

// NewStore builds an empty store seeded by the provided scenarios.
func NewStore(scenarios []Scenario) *Store {
	store := &Store{
		scenarios: map[string]*Scenario{},
		documents: map[string]map[string]*Document{},
		records:   map[string][]Record{},
		sequences: map[string]map[string]int{},
		fileNames: map[string]map[string]string{},
	}
	for _, scenario := range scenarios {
		scenarioCopy := scenario
		store.scenarios[scenario.ID] = &scenarioCopy
		store.documents[scenario.ID] = map[string]*Document{}
		store.sequences[scenario.ID] = map[string]int{}
		store.fileNames[scenario.ID] = map[string]string{}
		for index := range scenarioCopy.Documents {
			doc := scenarioCopy.Documents[index]
			docCopy := doc
			store.documents[scenario.ID][doc.ID] = &docCopy
		}
	}
	store.active = scenarios[0].ID
	return store
}

// ListScenarios returns scenario metadata in registration order.
func (s *Store) ListScenarios() []Scenario {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, 0, len(s.scenarios))
	for id := range s.scenarios {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]Scenario, 0, len(ids))
	for _, id := range ids {
		out = append(out, *s.scenarios[id])
	}
	return out
}

// ActiveScenario reports which scenario the page is currently viewing.
func (s *Store) ActiveScenario() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

// SetActiveScenario switches the demo context. This changes the displayed
// data only; records in other scenarios remain untouched.
func (s *Store) SetActiveScenario(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.scenarios[id]; !ok {
		return false
	}
	s.active = id
	return true
}

// Documents lists documents in a scenario.
func (s *Store) Documents(scenarioID string) []Document {
	s.mu.Lock()
	defer s.mu.Unlock()
	scenario := s.scenarios[scenarioID]
	if scenario == nil {
		return nil
	}
	out := make([]Document, 0, len(scenario.Documents))
	for _, doc := range scenario.Documents {
		if pointer, ok := s.documents[scenarioID][doc.ID]; ok {
			out = append(out, *pointer)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Document fetches one document.
func (s *Store) Document(scenarioID, docID string) (Document, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, ok := s.documents[scenarioID][docID]
	if !ok {
		return Document{}, false
	}
	return *doc, true
}

// NextSequence returns the next stable 1-based counter for a download bucket
// without mutating state, so previews are repeatable.
func (s *Store) NextSequence(scenarioID, documentID, version, date string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sequences[scenarioID][sequenceKey(documentID, version, date)] + 1
}

// Records returns all immutable download records of a scenario, newest first.
func (s *Store) Records(scenarioID string) []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	source := s.records[scenarioID]
	out := make([]Record, len(source))
	copy(out, source)
	reverseRecords(out)
	return out
}

func reverseRecords(records []Record) {
	for left, right := 0, len(records)-1; left < right; left, right = left+1, right-1 {
		records[left], records[right] = records[right], records[left]
	}
}

// FileNameTaken reports whether a planned name already exists in the scenario.
func (s *Store) FileNameTaken(scenarioID, fileName string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	recordID, ok := s.fileNames[scenarioID][fileName]
	return recordID, ok
}

// AppendRecord stores an immutable record, advances the stable sequence
// counter and reserves the file name. It returns ErrFileNameTaken instead of
// overwriting when the name collides; no state is mutated in that case.
func (s *Store) AppendRecord(scenarioID string, record Record) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.scenarios[scenarioID]; !ok {
		return Record{}, fmt.Errorf("unknown scenario %q", scenarioID)
	}
	if existingID, taken := s.fileNames[scenarioID][record.FileName]; taken {
		return Record{}, &ConflictError{ExistingRecordID: existingID, FileName: record.FileName}
	}

	s.recordCount++
	if record.ID == "" {
		record.ID = fmt.Sprintf("rec-%04d", s.recordCount)
	}
	if record.CreatedAt == "" {
		record.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}

	key := sequenceKey(record.DocumentID, record.Version, record.Date)
	s.sequences[scenarioID][key]++
	record.Sequence = s.sequences[scenarioID][key]

	s.records[scenarioID] = append(s.records[scenarioID], record)
	s.fileNames[scenarioID][record.FileName] = record.ID

	if doc, ok := s.documents[scenarioID][record.DocumentID]; ok {
		doc.LatestFileName = record.FileName
	}
	return record, nil
}

// ConflictError signals that a planned file name is already reserved.
type ConflictError struct {
	ExistingRecordID string
	FileName         string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("file name %q already used by record %s", e.FileName, e.ExistingRecordID)
}
