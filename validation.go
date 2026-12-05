package main

import (
	"fmt"
	"sort"
	"strings"
)

func validateDocuments(documents map[string]DocumentVersion) Validation {
	issues := make([]ValidationIssue, 0)
	seenByLanguage := map[string]map[string][]Section{}

	for _, language := range supportedLanguages {
		document := documents[language.Code]
		counts := map[string][]Section{}
		for _, section := range document.Sections {
			conceptID := strings.TrimSpace(section.ConceptID)
			if conceptID == "" {
				issues = append(issues, ValidationIssue{
					Code:      "missing-concept-id",
					Language:  language.Code,
					SectionID: section.ID,
					Title:     section.Title,
					Message:   fmt.Sprintf("章节「%s」缺少概念 ID，发布已阻止", section.Title),
				})
				continue
			}
			counts[conceptID] = append(counts[conceptID], section)
		}
		seenByLanguage[language.Code] = counts

		for conceptID, sections := range counts {
			if len(sections) < 2 {
				continue
			}
			sectionIDs := make([]string, 0, len(sections))
			for _, section := range sections {
				sectionIDs = append(sectionIDs, section.ID)
			}
			issues = append(issues, ValidationIssue{
				Code:       "duplicate-concept-id",
				Language:   language.Code,
				SectionID:  sections[len(sections)-1].ID,
				Title:      sections[len(sections)-1].Title,
				ConceptID:  conceptID,
				SectionIDs: sectionIDs,
				Message:    fmt.Sprintf("概念 ID「%s」在%s版本中重复 %d 次，发布已阻止", conceptID, language.Label, len(sections)),
			})
		}
	}

	conceptLanguages := map[string][]string{}
	for language, counts := range seenByLanguage {
		for conceptID := range counts {
			conceptLanguages[conceptID] = append(conceptLanguages[conceptID], language)
		}
	}
	conceptIDs := make([]string, 0, len(conceptLanguages))
	for conceptID := range conceptLanguages {
		conceptIDs = append(conceptIDs, conceptID)
	}
	sort.Strings(conceptIDs)
	for _, conceptID := range conceptIDs {
		if len(conceptLanguages[conceptID]) == len(supportedLanguages) {
			continue
		}
		issues = append(issues, ValidationIssue{
			Code:      "concept-language-gap",
			ConceptID: conceptID,
			Message:   fmt.Sprintf("概念「%s」未覆盖全部语言版本，跨语言映射不完整", conceptID),
		})
	}

	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Language == issues[j].Language {
			return issues[i].Code < issues[j].Code
		}
		return issues[i].Language < issues[j].Language
	})
	return Validation{
		Valid:       len(issues) == 0,
		IssueCount:  len(issues),
		Publishable: len(issues) == 0,
		Issues:      issues,
		CheckedAt:   nowISO(),
		Policy:      "duplicate_or_missing_concept_ids_block_release",
	}
}
