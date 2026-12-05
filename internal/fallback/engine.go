package fallback

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"fontfallback/internal/fontscan"
	"fontfallback/internal/manifest"
)

type loadedFont struct {
	font *fontscan.Font
	err  error
}

type Analyzer struct {
	bundle *manifest.Bundle
	cache  sync.Map // map[string]loadedFont
}

func NewAnalyzer(bundle *manifest.Bundle) *Analyzer {
	return &Analyzer{bundle: bundle}
}

func (a *Analyzer) Bundle() *manifest.Bundle { return a.bundle }

func (a *Analyzer) Font(id string) (*fontscan.Font, manifest.Font, error) {
	mf, ok := a.bundle.Manifest.Font(id)
	if !ok {
		return nil, manifest.Font{}, fmt.Errorf("unknown font id %q", id)
	}
	if cached, ok := a.cache.Load(id); ok {
		loaded := cached.(loadedFont)
		return loaded.font, mf, loaded.err
	}
	font, err := fontscan.Open(id, a.bundle.Manifest.FontPath(mf), mf.Format)
	loaded := loadedFont{font: font, err: err}
	a.cache.Store(id, loaded)
	return font, mf, err
}

func NormalizeOptions(in Options) Options {
	out := in
	if out.FontSizePx <= 0 {
		out.FontSizePx = 18
	}
	if out.ContainerWidthPx <= 0 {
		out.ContainerWidthPx = 620
	}
	if out.LineHeight <= 0 {
		out.LineHeight = 1.5
	}
	return out
}

func SelectionVersion(req AnalyzeRequest) string {
	canonical := struct {
		ManifestVersion string            `json:"manifestVersion"`
		Assignments     map[string]string `json:"assignments"`
		TextOverrides   map[string]string `json:"textOverrides"`
		Options         Options           `json:"options"`
	}{
		ManifestVersion: req.ManifestVersion,
		Assignments:     req.Assignments,
		TextOverrides:   req.TextOverrides,
		Options:         NormalizeOptions(req.Options),
	}
	raw, _ := json.Marshal(canonical)
	sum := sha256.Sum256(raw)
	return "sel-" + hex.EncodeToString(sum[:])[:12]
}

func EffectiveChain(defaultIDs []string, overrideID string) []string {
	chain := make([]string, 0, len(defaultIDs)+1)
	seen := map[string]bool{}
	if overrideID != "" {
		chain = append(chain, overrideID)
		seen[overrideID] = true
	}
	for _, id := range defaultIDs {
		if !seen[id] {
			chain = append(chain, id)
			seen[id] = true
		}
	}
	return chain
}

func (a *Analyzer) Analyze(req AnalyzeRequest) (*Data, error) {
	req.Options = NormalizeOptions(req.Options)
	requested := req.LanguageIDs
	if len(requested) == 0 {
		requested = make([]string, 0, len(a.bundle.Strings.Languages))
		for _, lang := range a.bundle.Strings.Languages {
			requested = append(requested, lang.ID)
		}
	}
	seen := map[string]bool{}
	languages := make([]LanguageResult, 0, len(requested))
	warnings := []string{}
	now := time.Now().UTC()
	for _, id := range requested {
		if seen[id] {
			continue
		}
		seen[id] = true
		lang, ok := a.bundle.Strings.Language(id)
		if !ok {
			return nil, fmt.Errorf("unknown language id %q", id)
		}
		text := lang.Text
		textSource := "manifest"
		if override, ok := req.TextOverrides[id]; ok {
			text = override
			textSource = "user-override"
		}
		override := req.Assignments[id]
		if override != "" {
			if _, ok := a.bundle.Manifest.Font(override); !ok {
				return nil, fmt.Errorf("unknown replacement font id %q for %s", override, id)
			}
		}
		effectiveIDs := EffectiveChain(lang.CandidateIDs, override)
		result := a.analyzeLanguage(lang, text, textSource, effectiveIDs, lang.CandidateIDs, req.Options, now)
		languages = append(languages, result)
		for _, candidate := range result.Candidates {
			if !candidate.Loaded {
				warnings = append(warnings, fmt.Sprintf("%s 的候选字体 %s 无法加载：%s", lang.Label, candidate.Name, candidate.LoadError))
			}
		}
	}
	sort.SliceStable(languages, func(i, j int) bool {
		return languageOrder(a.bundle.Strings.Languages, languages[i].LanguageID) <
			languageOrder(a.bundle.Strings.Languages, languages[j].LanguageID)
	})
	return &Data{
		Service:          ServiceName,
		APIVersion:       APIVersion,
		RequestVersion:   RequestVersion,
		ResponseVersion:  ResponseVersion,
		ManifestVersion:  a.bundle.Manifest.ManifestVersion,
		StringsVersion:   a.bundle.Strings.StringsVersion,
		SelectionVersion: SelectionVersion(req),
		ClientRequestID:  req.ClientRequestID,
		AnalyzedAt:       now,
		LanguageCount:    len(languages),
		Languages:        languages,
		Warnings:         warnings,
	}, nil
}

func languageOrder(all []manifest.Language, id string) int {
	for i, lang := range all {
		if lang.ID == id {
			return i
		}
	}
	return len(all)
}

func (a *Analyzer) buildCandidates(ids []string) []Candidate {
	out := make([]Candidate, 0, len(ids))
	for pos, id := range ids {
		mf, _ := a.bundle.Manifest.Font(id)
		candidate := Candidate{
			Position:        pos,
			FontID:          id,
			Name:            mf.Name,
			Family:          mf.Family,
			File:            mf.File,
			ResolvedPath:    a.bundle.Manifest.FontPath(mf),
			Format:          mf.Format,
			Role:            mf.Role,
			DeclaredScripts: append([]string(nil), mf.DeclaredScripts...),
			Note:            mf.Note,
		}
		font, _, err := a.Font(id)
		if err != nil {
			candidate.Loaded = false
			candidate.LoadError = err.Error()
		} else {
			candidate.Loaded = true
			candidate.ActualFamily = font.FamilyName
			candidate.SHA256 = font.SHA256
			candidate.UnitsPerEm = font.UnitsPerEm
		}
		out = append(out, candidate)
	}
	return out
}
