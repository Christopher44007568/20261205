package fallback

import (
	"fmt"
	"time"

	"fontfallback/internal/manifest"
)

func (a *Analyzer) analyzeLanguage(
	lang manifest.Language,
	text string,
	textSource string,
	effectiveIDs []string,
	baselineIDs []string,
	opts Options,
	now time.Time,
) LanguageResult {
	candidates := a.buildCandidates(effectiveIDs)
	glyphs := make([]GlyphObservation, 0, len([]rune(text)))
	missingGroups := map[string]*EvidenceGroup{}
	unverifiedGroups := map[string]*EvidenceGroup{}
	missingOrder := []string{}
	unverifiedOrder := []string{}
	fallbackEvidence := []GlyphObservation{}

	counts := struct {
		covered, primary, fallback, missing, unverified int
	}{}
	allCandidatesReadable := len(effectiveIDs) > 0

	for index, r := range []rune(text) {
		obs := GlyphObservation{
			Index:            index,
			Char:             string(r),
			Codepoint:        CodepointLabel(r),
			CodepointDecimal: int(r),
			Script:           ScriptName(r),
			Attempts:         []GlyphCheck{},
		}
		var resolved *ResolvedFont
		for position, fontID := range effectiveIDs {
			mf, _ := a.bundle.Manifest.Font(fontID)
			check := GlyphCheck{FontID: fontID, FontName: mf.Name}
			font, _, err := a.Font(fontID)
			if err != nil || font == nil {
				check.Readable = false
				check.Error = err.Error()
				check.Evidence.Detail = "字体文件不可读或 SFNT 表解析失败；不能据此判断覆盖"
				obs.Attempts = append(obs.Attempts, check)
				allCandidatesReadable = false
				continue
			}
			check.Readable = true
			evidence := font.CheckRune(r)
			check.Evidence = evidence
			if evidence.Found {
				if advance, ok := font.AdvanceEm(evidence.GlyphID); ok {
					check.AdvanceEm = round2(advance*10000) / 10000
					check.AdvancePx = round2(advance * opts.FontSizePx)
				}
			}
			obs.Attempts = append(obs.Attempts, check)
			if evidence.Covered && resolved == nil {
				advancePx := 0.0
				if check.AdvancePx != 0 {
					advancePx = check.AdvancePx
				} else if advance, ok := font.AdvanceEm(evidence.GlyphID); ok {
					advancePx = round2(advance * opts.FontSizePx)
				}
				resolved = &ResolvedFont{
					FontID:         fontID,
					FontName:       mf.Name,
					GlyphID:        evidence.GlyphID,
					ChainPosition:  position,
					EvidenceDetail: evidence.Detail,
					AdvancePx:      advancePx,
				}
			}
		}

		switch {
		case resolved != nil && resolved.ChainPosition == 0:
			obs.Status = StatusCovered
			obs.Resolved = resolved
			counts.covered++
			counts.primary++
		case resolved != nil:
			obs.Status = StatusFallback
			obs.Resolved = resolved
			counts.covered++
			counts.fallback++
			fallbackEvidence = append(fallbackEvidence, obs)
		case allCandidatesReadable:
			obs.Status = StatusMissing
			counts.missing++
			addEvidenceGroup(missingGroups, &missingOrder, obs, StatusMissing)
		default:
			obs.Status = StatusUnverified
			counts.unverified++
			addEvidenceGroup(unverifiedGroups, &unverifiedOrder, obs, StatusUnverified)
		}
		glyphs = append(glyphs, obs)
	}

	missingEvidence := orderedGroups(missingGroups, missingOrder)
	unverifiedEvidence := orderedGroups(unverifiedGroups, unverifiedOrder)
	baselineLayout := BuildLayoutReport(a, text, baselineIDs, opts)
	currentLayout := BuildLayoutReport(a, text, effectiveIDs, opts)
	diff := BuildLayoutDiff(baselineLayout, currentLayout)
	summary := buildSummary(text, candidates, counts, missingEvidence, unverifiedEvidence)

	return LanguageResult{
		LanguageID:         lang.ID,
		Label:              lang.Label,
		NativeLabel:        lang.NativeLabel,
		Script:             lang.Script,
		TextUsed:           text,
		TextSource:         textSource,
		Candidates:         candidates,
		BaselineIDs:        append([]string(nil), baselineIDs...),
		EffectiveIDs:       append([]string(nil), effectiveIDs...),
		Glyphs:             glyphs,
		MissingEvidence:    missingEvidence,
		UnverifiedEvidence: unverifiedEvidence,
		FallbackEvidence:   fallbackEvidence,
		Summary:            summary,
		BaselineLayout:     baselineLayout,
		CurrentLayout:      currentLayout,
		LayoutDiff:         diff,
		AnalyzedAt:         now,
	}
}

func addEvidenceGroup(groups map[string]*EvidenceGroup, order *[]string, obs GlyphObservation, status string) {
	key := obs.Codepoint
	group, ok := groups[key]
	if !ok {
		group = &EvidenceGroup{
			Status:    status,
			Char:      obs.Char,
			Codepoint: obs.Codepoint,
			Script:    obs.Script,
			Checks:    append([]GlyphCheck{}, obs.Attempts...),
		}
		groups[key] = group
		*order = append(*order, key)
	}
	group.Occurrences++
	group.Positions = append(group.Positions, obs.Index)
}

func orderedGroups(groups map[string]*EvidenceGroup, order []string) []EvidenceGroup {
	out := make([]EvidenceGroup, 0, len(order))
	for _, key := range order {
		out = append(out, *groups[key])
	}
	return out
}

func fontLoadFailureNames(candidates []Candidate) []string {
	names := []string{}
	for _, candidate := range candidates {
		if !candidate.Loaded {
			names = append(names, fmt.Sprintf("%s（%s）", candidate.Name, candidate.FontID))
		}
	}
	return names
}
