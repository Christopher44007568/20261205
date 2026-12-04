package formerr

import (
	"sync"

	"formerr/internal/i18n"
)

// Source is an origin object that contributes error records (for example a
// validation rule set or a backend response). Records carry SourceID.
type Source struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// RegionKey identifies a recomputation region. Field regions are keyed by the
// stable FieldKey; summary and focus are global regions.
type RegionKey string

const (
	RegionSummary RegionKey = "summary"
	RegionFocus   RegionKey = "focus"
)

// FieldRegion returns the region key for one field.
func FieldRegion(field FieldKey) RegionKey { return RegionKey("field:" + string(field)) }

// Delta describes what an incremental update recomputed.
type Delta struct {
	Action            string        `json:"action"`
	SourceID          string        `json:"sourceId,omitempty"`
	Locale            string        `json:"locale"`
	AffectedFields    []FieldKey    `json:"affectedFields"`
	RecomputedRegions []RegionKey   `json:"recomputedRegions"`
	CachedRegions     []RegionKey   `json:"cachedRegions"`
	Presentation      *Presentation `json:"presentation"`
}

// IncrementalPresenter keeps cached region views and recomputes only the
// regions invalidated by a source change. Region call counters make the
// "only affected regions" guarantee observable in tests and diagnostics.
type IncrementalPresenter struct {
	mu        sync.Mutex
	presenter *Presenter
	locale    string

	sources map[string]*Source
	records []ErrorRecord

	fieldCache   map[FieldKey]*FieldView
	summaryCache *Summary
	focusCache   *FocusInfo
	dirty        map[RegionKey]bool

	// RegionCalls counts actual region recomputations (cache misses).
	RegionCalls map[RegionKey]int
}

// NewIncrementalPresenter wraps a Presenter with region caching.
func NewIncrementalPresenter(presenter *Presenter, locale string) *IncrementalPresenter {
	return &IncrementalPresenter{
		presenter:   presenter,
		locale:      i18n.NormalizeLocale(locale),
		sources:     make(map[string]*Source),
		fieldCache:  make(map[FieldKey]*FieldView),
		dirty:       make(map[RegionKey]bool),
		RegionCalls: make(map[RegionKey]int),
	}
}

// Locale returns the active locale.
func (ip *IncrementalPresenter) Locale() string {
	ip.mu.Lock()
	defer ip.mu.Unlock()
	return ip.locale
}

// RegionCallCount returns how many times a region was actually recomputed.
func (ip *IncrementalPresenter) RegionCallCount(region RegionKey) int {
	ip.mu.Lock()
	defer ip.mu.Unlock()
	return ip.RegionCalls[region]
}

// Sync performs the initial full load (or a full replacement of sources and
// records), recomputing every region.
func (ip *IncrementalPresenter) Sync(locale string, sources []Source, records []ErrorRecord) (*Delta, error) {
	ip.mu.Lock()
	defer ip.mu.Unlock()

	ip.locale = i18n.NormalizeLocale(locale)
	ip.sources = make(map[string]*Source, len(sources))
	for i := range sources {
		source := sources[i]
		ip.sources[source.ID] = &source
	}
	ip.records = append([]ErrorRecord(nil), records...)
	ip.fieldCache = make(map[FieldKey]*FieldView)
	ip.summaryCache = nil
	ip.focusCache = nil
	ip.dirty = make(map[RegionKey]bool)
	ip.RegionCalls = make(map[RegionKey]int)
	for _, group := range MergeByField(ip.records) {
		ip.dirty[FieldRegion(group.Field)] = true
	}
	ip.dirty[RegionSummary] = true
	ip.dirty[RegionFocus] = true
	return ip.buildDeltaLocked("init", "", nil)
}

// UpsertSource replaces all records contributed by one source and updates the
// source registry. Affected fields are the union of the source's old and new
// fields; all other field regions stay cached.
func (ip *IncrementalPresenter) UpsertSource(source Source, records []ErrorRecord) (*Delta, error) {
	ip.mu.Lock()
	defer ip.mu.Unlock()

	affected := ip.sourceFieldsLocked(source.ID)
	filtered := ip.records[:0]
	for _, record := range ip.records {
		if record.SourceID != source.ID {
			filtered = append(filtered, record)
		}
	}
	for _, record := range records {
		record.SourceID = source.ID
		filtered = append(filtered, record)
		affected = append(affected, record.Field)
	}
	ip.records = filtered
	copySource := source
	ip.sources[source.ID] = &copySource

	return ip.invalidateAndBuildLocked("upsert_source", source.ID, uniqueFields(affected))
}

// DeleteSource removes a source object and all records it contributed. Only
// the fields touched by that source, plus the global summary/focus regions,
// are invalidated and recomputed; unrelated field regions are served from
// cache.
func (ip *IncrementalPresenter) DeleteSource(sourceID string) (*Delta, error) {
	ip.mu.Lock()
	defer ip.mu.Unlock()

	affected := ip.sourceFieldsLocked(sourceID)
	filtered := ip.records[:0]
	for _, record := range ip.records {
		if record.SourceID != sourceID {
			filtered = append(filtered, record)
		}
	}
	ip.records = filtered
	delete(ip.sources, sourceID)

	return ip.invalidateAndBuildLocked("delete_source", sourceID, uniqueFields(affected))
}

// SetLocale changes language. Every message region is invalidated because
// localized text changes for all fields; anchors and form data are untouched.
func (ip *IncrementalPresenter) SetLocale(locale string) (*Delta, error) {
	ip.mu.Lock()
	defer ip.mu.Unlock()

	ip.locale = i18n.NormalizeLocale(locale)
	for field := range ip.fieldCache {
		ip.dirty[FieldRegion(field)] = true
	}
	for _, group := range MergeByField(ip.records) {
		ip.dirty[FieldRegion(group.Field)] = true
	}
	ip.dirty[RegionSummary] = true
	ip.dirty[RegionFocus] = true
	return ip.buildDeltaLocked("set_locale", "", nil)
}

// Presentation returns the current assembled presentation, recomputing any
// regions that are missing or dirty.
func (ip *IncrementalPresenter) Presentation() (*Presentation, error) {
	ip.mu.Lock()
	defer ip.mu.Unlock()
	delta, err := ip.buildDeltaLocked("render", "", nil)
	if err != nil {
		return nil, err
	}
	return delta.Presentation, nil
}

func (ip *IncrementalPresenter) sourceFieldsLocked(sourceID string) []FieldKey {
	seen := make(map[FieldKey]bool)
	fields := make([]FieldKey, 0)
	for _, record := range ip.records {
		if record.SourceID == sourceID && !seen[record.Field] {
			seen[record.Field] = true
			fields = append(fields, record.Field)
		}
	}
	return fields
}

func (ip *IncrementalPresenter) invalidateAndBuildLocked(action, sourceID string, affected []FieldKey) (*Delta, error) {
	for _, field := range affected {
		region := FieldRegion(field)
		ip.dirty[region] = true
		delete(ip.fieldCache, field)
	}
	ip.dirty[RegionSummary] = true
	ip.dirty[RegionFocus] = true
	return ip.buildDeltaLocked(action, sourceID, affected)
}

// buildDeltaLocked recomputes dirty/missing regions only and assembles the
// presentation from cached region views.
func (ip *IncrementalPresenter) buildDeltaLocked(action, sourceID string, affected []FieldKey) (*Delta, error) {
	catalog, canonical, err := ip.presenter.Catalog(ip.locale)
	if err != nil {
		return nil, err
	}
	groups := MergeByField(ip.records)

	delta := &Delta{
		Action:            action,
		SourceID:          sourceID,
		Locale:            canonical,
		AffectedFields:    append([]FieldKey(nil), affected...),
		RecomputedRegions: make([]RegionKey, 0),
		CachedRegions:     make([]RegionKey, 0),
	}

	for _, group := range groups {
		field := group.Field
		region := FieldRegion(field)
		if _, cached := ip.fieldCache[field]; cached && !ip.dirty[region] {
			delta.CachedRegions = append(delta.CachedRegions, region)
			continue
		}
		ip.RegionCalls[region]++
		rendered := ip.presenter.RenderFieldView(catalog, canonical, group)
		copied := rendered
		ip.fieldCache[field] = &copied
		delete(ip.dirty, region)
		delta.RecomputedRegions = append(delta.RecomputedRegions, region)
	}

	if ip.summaryCache != nil && !ip.dirty[RegionSummary] {
		delta.CachedRegions = append(delta.CachedRegions, RegionSummary)
	} else {
		ip.RegionCalls[RegionSummary]++
		summary := ip.presenter.RenderSummary(catalog, ip.records)
		ip.summaryCache = &summary
		delete(ip.dirty, RegionSummary)
		delta.RecomputedRegions = append(delta.RecomputedRegions, RegionSummary)
	}

	if ip.focusCache != nil && !ip.dirty[RegionFocus] {
		delta.CachedRegions = append(delta.CachedRegions, RegionFocus)
	} else {
		ip.RegionCalls[RegionFocus]++
		if focus := ip.presenter.RenderFocus(catalog, groups); focus != nil {
			focusCopy := *focus
			ip.focusCache = &focusCopy
		} else {
			ip.focusCache = nil
		}
		delete(ip.dirty, RegionFocus)
		delta.RecomputedRegions = append(delta.RecomputedRegions, RegionFocus)
	}

	assembled := &Presentation{
		Locale:         canonical,
		CatalogVersion: catalog.SchemaVersion,
		Fields:         make([]FieldView, 0, len(groups)),
		Order:          make([]FieldKey, 0, len(groups)),
		Diagnostics:    make([]Diagnostic, 0),
		Summary:        *ip.summaryCache,
	}
	for _, group := range groups {
		field := group.Field
		assembled.Order = append(assembled.Order, field)
		if cached, ok := ip.fieldCache[field]; ok {
			assembled.Fields = append(assembled.Fields, *cached)
			for _, viewError := range cached.Errors {
				if viewError.Unknown && viewError.Diagnostic != nil {
					assembled.Diagnostics = append(assembled.Diagnostics, *viewError.Diagnostic)
				}
			}
		}
	}
	if ip.focusCache != nil {
		focusCopy := *ip.focusCache
		assembled.Focus = &focusCopy
	}
	delta.Presentation = assembled
	return delta, nil
}

func uniqueFields(fields []FieldKey) []FieldKey {
	seen := make(map[FieldKey]bool)
	result := make([]FieldKey, 0, len(fields))
	for _, field := range fields {
		if field == "" || seen[field] {
			continue
		}
		seen[field] = true
		result = append(result, field)
	}
	return result
}
