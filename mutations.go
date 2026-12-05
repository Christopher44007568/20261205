package main

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

var (
	errSectionNotFound = errors.New("section not found")
	errLinkNotFound    = errors.New("link not found")
	errInvalidConcept  = errors.New("invalid concept id")
	errConceptMissing  = errors.New("concept not available in target language")
)

func validConceptID(conceptID string) bool {
	if conceptID == "" {
		return false
	}
	for _, r := range conceptID {
		if unicode.IsLower(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func (s *Store) UpdateSection(sectionID, conceptID, title string, updateTitle bool) (StateSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	language := ""
	for code, document := range s.documents {
		for index := range document.Sections {
			if document.Sections[index].ID != sectionID {
				continue
			}
			if conceptID != "" && !validConceptID(conceptID) {
				return StateSnapshot{}, errInvalidConcept
			}
			if conceptID != "" {
				document.Sections[index].ConceptID = conceptID
				document.Sections[index].Anchor = anchorForConcept(conceptID)
			}
			if updateTitle && strings.TrimSpace(title) != "" {
				document.Sections[index].Title = strings.TrimSpace(title)
			}
			s.documents[code] = document
			language = code
			break
		}
		if language != "" {
			break
		}
	}
	if language == "" {
		return StateSnapshot{}, errSectionNotFound
	}
	s.dirty = true
	s.revision++
	return s.snapshotWithoutLock(language), nil
}

func (s *Store) DeleteSection(sectionID string) (StateSnapshot, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for code, document := range s.documents {
		for index, section := range document.Sections {
			if section.ID != sectionID {
				continue
			}
			document.Sections = append(document.Sections[:index], document.Sections[index+1:]...)
			s.documents[code] = document
			affected := s.detachLinksLocked(code, section)
			s.dirty = true
			s.revision++
			return s.snapshotWithoutLock(code), affected, nil
		}
	}
	return StateSnapshot{}, nil, errSectionNotFound
}

func (s *Store) detachLinksLocked(language string, section Section) []string {
	affected := make([]string, 0)
	for index := range s.links {
		link := &s.links[index]
		if link.Language != language || strings.TrimSpace(link.TargetConcept) == "" {
			continue
		}
		if link.TargetConcept != section.ConceptID {
			continue
		}
		link.DetachedAt = nowISO()
		link.DetachedFrom = section.Title
		affected = append(affected, link.ID)
	}
	return affected
}

func (s *Store) RepairLink(linkID, conceptID string) (StateSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !validConceptID(conceptID) {
		return StateSnapshot{}, errInvalidConcept
	}
	for index := range s.links {
		link := &s.links[index]
		if link.ID != linkID {
			continue
		}
		document := s.documents[link.Language]
		if !conceptExists(document, conceptID) {
			return StateSnapshot{}, errConceptMissing
		}
		link.TargetConcept = conceptID
		link.DetachedAt = ""
		link.DetachedFrom = ""
		link.RepairedAt = nowISO()
		link.Note = "人工修复：旧链接来源保持不变"
		s.dirty = true
		s.revision++
		return s.snapshotWithoutLock(link.Language), nil
	}
	return StateSnapshot{}, errLinkNotFound
}

func (s *Store) Publish() PublishResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	validation := validateDocuments(s.documents)
	if !validation.Publishable {
		return PublishResult{
			Status:  "blocked",
			Message: fmt.Sprintf("发布已阻止：发现 %d 项概念 ID 结构问题", validation.IssueCount),
			Issues:  validation.Issues,
		}
	}
	s.publishedAt = nowISO()
	s.dirty = false
	s.revision++
	concepts := buildConcepts(s.documents)
	manifest := make([]string, 0, len(concepts))
	for _, concept := range concepts {
		manifest = append(manifest, concept.ID+" -> "+concept.Anchor)
	}
	return PublishResult{
		Status:      "published",
		Message:     fmt.Sprintf("已发布 %d 个跨语言概念锚点", len(manifest)),
		PublishedAt: s.publishedAt,
		Manifest:    manifest,
	}
}

func (s *Store) Reset() StateSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetLocked()
	return s.snapshotWithoutLock("zh")
}

func (s *Store) snapshotWithoutLock(activeLanguage string) StateSnapshot {
	documents := s.cloneDocumentsLocked()
	links := s.cloneLinksLocked()
	s.deriveLinkStatesLocked(links, documents)
	validation := validateDocuments(documents)
	return StateSnapshot{
		Status:         "ok",
		Message:        "文档目录已更新",
		PublishedAt:    s.publishedAt,
		Dirty:          s.dirty,
		Languages:      append([]Language(nil), s.languages...),
		ActiveLanguage: activeLanguage,
		Documents:      documents,
		Concepts:       buildConcepts(documents),
		Links:          links,
		Validation:     validation,
		GeneratedAt:    nowISO(),
	}
}
