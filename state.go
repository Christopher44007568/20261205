package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode"
)

type Store struct {
	mu             sync.RWMutex
	languages      []Language
	documents      map[string]DocumentVersion
	links          []Link
	activeLanguage string
	publishedAt    string
	dirty          bool
	revision       int
}

func NewStore() *Store {
	store := &Store{}
	store.resetLocked()
	return store
}

func (s *Store) resetLocked() {
	s.languages = append([]Language(nil), supportedLanguages...)
	s.documents = seedDocuments()
	s.links = seedLinks()
	s.activeLanguage = "zh"
	s.publishedAt = ""
	s.dirty = true
	s.revision++
}

func (s *Store) Snapshot(activeLanguage string) StateSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	language := activeLanguage
	if !s.hasLanguageLocked(language) {
		language = s.activeLanguage
	}
	documents := s.cloneDocumentsLocked()
	links := s.cloneLinksLocked()
	s.deriveLinkStatesLocked(links, documents)
	validation := validateDocuments(documents)
	return StateSnapshot{
		Status:         "ok",
		Message:        "文档目录已加载",
		PublishedAt:    s.publishedAt,
		Dirty:          s.dirty,
		Languages:      append([]Language(nil), s.languages...),
		ActiveLanguage: language,
		Documents:      documents,
		Concepts:       buildConcepts(documents),
		Links:          links,
		Validation:     validation,
		GeneratedAt:    nowISO(),
	}
}

func (s *Store) ProxyPayload(activeLanguage string) MockPayload {
	state := s.Snapshot(activeLanguage)
	return MockPayload{
		Version:        fmt.Sprintf("mock.2026-12-05.r%d", s.revisionValue()),
		Languages:      state.Languages,
		ActiveLanguage: state.ActiveLanguage,
		Documents:      state.Documents,
		Concepts:       state.Concepts,
		Links:          state.Links,
		Validation:     state.Validation,
		Render: RenderHints{
			AnchorPrefix:     "concept-",
			ScrollContainer:  "#doc-scroll",
			TitleIndependent: true,
		},
		GeneratedAt: state.GeneratedAt,
	}
}

func (s *Store) revisionValue() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.revision
}

func (s *Store) hasLanguageLocked(code string) bool {
	for _, language := range s.languages {
		if language.Code == code {
			return true
		}
	}
	return false
}

func (s *Store) cloneDocumentsLocked() map[string]DocumentVersion {
	documents := make(map[string]DocumentVersion, len(s.documents))
	for code, document := range s.documents {
		sections := make([]Section, len(document.Sections))
		copy(sections, document.Sections)
		documents[code] = DocumentVersion{Language: document.Language, Sections: sections}
	}
	return documents
}

func (s *Store) cloneLinksLocked() []Link {
	links := make([]Link, len(s.links))
	copy(links, s.links)
	return links
}

func (s *Store) deriveLinkStatesLocked(links []Link, documents map[string]DocumentVersion) {
	for index := range links {
		link := &links[index]
		switch {
		case link.DetachedAt != "":
			link.Status = "pending"
			link.Note = fmt.Sprintf("章节「%s」已删除；等待重新映射，不匹配相近标题", link.DetachedFrom)
		case strings.TrimSpace(link.TargetConcept) == "":
			link.Status = "dangling"
			link.Note = "未指定目标概念；需要人工修复"
		case conceptExists(documents[link.Language], link.TargetConcept):
			link.Status = "resolved"
			link.Note = "已按概念 ID 解析"
		default:
			link.Status = "pending"
			link.Note = fmt.Sprintf("概念 %s 在 %s 版本中暂不可用", link.TargetConcept, link.Language)
		}
	}
}

func conceptExists(document DocumentVersion, conceptID string) bool {
	for _, section := range document.Sections {
		if section.ConceptID == conceptID {
			return true
		}
	}
	return false
}

func anchorForConcept(conceptID string) string {
	slug := strings.TrimSpace(strings.ToLower(conceptID))
	if slug == "" {
		return "concept-unmapped"
	}
	var b strings.Builder
	lastDash := false
	for _, r := range slug {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	clean := strings.Trim(b.String(), "-")
	if clean == "" {
		clean = "unmapped"
	}
	return "concept-" + clean
}

func buildConcepts(documents map[string]DocumentVersion) []Concept {
	type aggregate struct {
		titles     map[string]string
		anchorMap  map[string]string
		sectionIDs map[string]string
		usages     int
	}
	aggregates := map[string]*aggregate{}
	for _, language := range supportedLanguages {
		for _, section := range documents[language.Code].Sections {
			if strings.TrimSpace(section.ConceptID) == "" {
				continue
			}
			item := aggregates[section.ConceptID]
			if item == nil {
				item = &aggregate{
					titles:     map[string]string{},
					anchorMap:  map[string]string{},
					sectionIDs: map[string]string{},
				}
				aggregates[section.ConceptID] = item
			}
			item.titles[language.Code] = section.Title
			item.anchorMap[language.Code] = section.Anchor
			item.sectionIDs[language.Code] = section.ID
			item.usages++
		}
	}
	concepts := make([]Concept, 0, len(aggregates))
	for id, item := range aggregates {
		health := "healthy"
		if item.usages > len(supportedLanguages) {
			health = "conflict"
		} else if len(item.titles) < len(supportedLanguages) {
			health = "partial"
		}
		concepts = append(concepts, Concept{
			ID: id, Anchor: anchorForConcept(id), Titles: item.titles,
			AnchorMap: item.anchorMap, SectionIDs: item.sectionIDs, Health: health,
		})
	}
	sort.Slice(concepts, func(i, j int) bool { return concepts[i].ID < concepts[j].ID })
	return concepts
}
