package negotiate

// scoredPref is the minimal preference view walked by the profile pipelines.
type scoredPref struct {
	Raw string
	Tag Tag
	Q   float64
}

func chainForProfile(profile string) func(Tag) []Candidate {
	if profile == ProfileRegion || profile == ProfileCombined {
		return ChainLeveled
	}
	return SimpleChain
}

func newResult(version, profile string) Result {
	return Result{
		Version:      version,
		VersionLabel: VersionLabel(version),
		Profile:      profile,
		Source:       "auto",
		Trace:        make([]TraceStep, 0),
		Warnings:     make([]string, 0),
	}
}

// walkPreferences tries every candidate of every sorted preference in order.
// It appends one TraceStep per attempted candidate and returns the first
// selected canonical tag ("" when nothing matched).
func walkPreferences(prefs []scoredPref, available map[string]string, chain func(Tag) []Candidate, trace *[]TraceStep) string {
	for pi, pref := range prefs {
		if pref.Q == 0 {
			*trace = append(*trace, TraceStep{
				PrefIndex: pi, Raw: pref.Raw, Canonical: pref.Tag.String(), Q: pref.Q,
				Candidate: pref.Tag.String(), Level: "exact", Matched: false,
				Reason: "权重 q=0 表示不可接受，跳过该偏好",
			})
			continue
		}
		for _, cand := range chain(pref.Tag) {
			step := TraceStep{
				PrefIndex: pi, Raw: pref.Raw, Canonical: pref.Tag.String(),
				Q: pref.Q, Candidate: cand.Tag, Level: cand.Level,
			}
			if _, ok := available[cand.Tag]; ok {
				step.Matched = true
				step.Selected = true
				step.Reason = "候选标记命中本地可用语言"
				*trace = append(*trace, step)
				return cand.Tag
			}
			step.Reason = "本地可用集合中不存在该候选标记"
			*trace = append(*trace, step)
		}
	}
	return ""
}

// finalizeSelection fills the default fallback, the auto reference and the
// manual override precedence, mirroring the baseline engine semantics.
func finalizeSelection(result *Result, req Request, available map[string]string, extra []string, selected string) {
	if selected == "" {
		selected = DefaultSelection(available, extra)
		if selected != "" {
			result.Trace = append(result.Trace, TraceStep{
				Candidate: selected, Level: "default", Matched: true, Selected: true,
				Reason: "所有偏好均未命中，回退到本地默认语言",
			})
		} else {
			result.Warnings = append(result.Warnings, "本地可用语言集合为空，无法协商")
		}
	}
	result.AutoSelected = selected
	result.Selected = selected
	result.SelectedName = Label(selected)
	applyOverride(result, req.Override, available)
}

// negotiateRegion is the v2-region profile: legacy parsing/ordering with the
// leveled region/script fallback chain from parallel change A.
func (e *Engine) negotiateRegion(req Request) Result {
	result := newResult(VersionV2Region, ProfileRegion)
	available, extra := AvailableIndex(req.Available)
	prefs := ParseLegacy(req.PreferencesText)
	scored := make([]scoredPref, 0, len(prefs))
	for _, pref := range prefs {
		scored = append(scored, scoredPref{Raw: pref.Raw, Tag: pref.Tag, Q: pref.Weight})
	}
	selected := walkPreferences(scored, available, ChainLeveled, &result.Trace)
	finalizeSelection(&result, req, available, extra, selected)
	return result
}

// negotiateNormalized is the v2-normalize / v2 combined profile. Both first
// run the hardened normalization from parallel change B; the combined v2
// profile additionally uses the leveled chain from change A.
func (e *Engine) negotiateNormalized(req Request, profile string) Result {
	version := VersionV2Normalize
	if profile == ProfileCombined {
		version = VersionV2
	}
	result := newResult(version, profile)
	available, extra := AvailableIndex(req.Available)
	norm := NormalizePreferences(req.PreferencesText)
	result.Report = &norm.Report

	scored := make([]scoredPref, 0, len(norm.Entries))
	for _, entry := range norm.Entries {
		scored = append(scored, scoredPref{Raw: entry.Raw, Tag: entry.Tag, Q: entry.Weight})
	}
	selected := walkPreferences(scored, available, chainForProfile(profile), &result.Trace)
	finalizeSelection(&result, req, available, extra, selected)
	return result
}

// NegotiateAll runs the same auto-negotiation input through every registered
// profile and returns results in registry order. The override is intentionally
// dropped so the comparison exposes revision-level differences rather than
// the user's manual choice.
func (e *Engine) NegotiateAll(req Request) []Result {
	results := make([]Result, 0, len(SupportedVersions()))
	for _, version := range SupportedVersions() {
		profileReq := req
		profileReq.Version = version
		profileReq.Override = ""
		results = append(results, e.Negotiate(profileReq))
	}
	return results
}
