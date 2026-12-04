package locale

import "sort"

// Compare 比较基准资源包与多个目标资源包。
// 每个包独立解析：单个包的语法错误只隔离该包，其余包照常比较。
func Compare(req CompareRequest) Report {
	report := Report{BaseName: req.BaseName}

	base, baseErr := ParsePackage(req.Base.Content)
	if baseErr != nil {
		// 基准包无法解析时，无法进行任何有意义的比较；
		// 每个目标包都显式标记为失败，而不是输出看似成功的空结果。
		for _, pkg := range req.Packages {
			pr := newFailedPackage(pkg, &ParseError{
				Message: "base package unparseable: " + baseErr.Message,
				Offset:  baseErr.Offset,
			})
			report.Packages = append(report.Packages, pr)
		}
		report.Summary = buildOverallSummary(report.Packages)
		return report
	}

	for _, pkg := range req.Packages {
		report.Packages = append(report.Packages, CompareOne(base, req.BaseName, pkg))
	}
	report.Summary = buildOverallSummary(report.Packages)
	return report
}

// CompareOne 比较单个资源包与已解析的基准包。
// 修复一个文件后只需调用本方法重算该包，再重建总体汇总，
// 不触碰其他包的报告。
func CompareOne(base *Flattened, baseName string, pkg PackageInput) PackageReport {
	pr := PackageReport{
		PackageName:   pkg.Name,
		Language:      pkg.Language,
		MissingKeys:   []string{},
		ExtraKeys:     []string{},
		Renames:       []Rename{},
		VariableDiffs: []VarDiff{},
		PluralDiffs:   []PluralDiff{},
	}

	target, perr := ParsePackage(pkg.Content)
	if perr != nil {
		pr.ParseError = perr
		pr.Summary = PackageSummary{ParsedOK: false, HasAnyIssue: true}
		return pr
	}

	pr.Summary.ParsedOK = true

	missing, extra, renames := diffKeys(base, target)
	pr.MissingKeys = ensureStrings(missing)
	pr.ExtraKeys = ensureStrings(extra)
	pr.Renames = ensureRenames(renames)

	pr.VariableDiffs = ensureVarDiffs(diffVariables(base, target))
	pr.PluralDiffs = ensurePluralDiffs(diffPlurals(base, target, pkg.Language))

	pr.Summary.MissingKeys = len(pr.MissingKeys)
	pr.Summary.ExtraKeys = len(pr.ExtraKeys)
	pr.Summary.Renames = len(pr.Renames)
	pr.Summary.VariableDiffs = len(pr.VariableDiffs)
	pr.Summary.PluralDiffs = len(pr.PluralDiffs)
	pr.Summary.HasAnyIssue = pr.Summary.MissingKeys > 0 ||
		pr.Summary.ExtraKeys > 0 ||
		pr.Summary.Renames > 0 ||
		pr.Summary.VariableDiffs > 0 ||
		pr.Summary.PluralDiffs > 0

	_ = baseName
	return pr
}

func ensureStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func ensureRenames(in []Rename) []Rename {
	if in == nil {
		return []Rename{}
	}
	return in
}

func ensureVarDiffs(in []VarDiff) []VarDiff {
	if in == nil {
		return []VarDiff{}
	}
	return in
}

func ensurePluralDiffs(in []PluralDiff) []PluralDiff {
	if in == nil {
		return []PluralDiff{}
	}
	return in
}

func newFailedPackage(pkg PackageInput, perr *ParseError) PackageReport {
	return PackageReport{
		PackageName:   pkg.Name,
		Language:      pkg.Language,
		ParseError:    perr,
		MissingKeys:   []string{},
		ExtraKeys:     []string{},
		Renames:       []Rename{},
		VariableDiffs: []VarDiff{},
		PluralDiffs:   []PluralDiff{},
		Summary:       PackageSummary{ParsedOK: false, HasAnyIssue: true},
	}
}

// diffKeys 计算键集合差异，并将“值完全一致的一对一变化”识别为重命名。
// 重命名键从缺失键、多余键中剔除，三类结果分开返回。
func diffKeys(base, target *Flattened) (missing, extra []string, renames []Rename) {
	baseSet := map[string]bool{}
	targetSet := map[string]bool{}
	for _, k := range base.Keys {
		baseSet[k] = true
	}
	for _, k := range target.Keys {
		targetSet[k] = true
	}

	var rawMissing, rawExtra []string
	for _, k := range base.Keys {
		if !targetSet[k] {
			rawMissing = append(rawMissing, k)
		}
	}
	for _, k := range target.Keys {
		if !baseSet[k] {
			rawExtra = append(rawExtra, k)
		}
	}

	renames, usedMissing, usedExtra := matchRenames(base, target, rawMissing, rawExtra)
	for _, k := range rawMissing {
		if !usedMissing[k] {
			missing = append(missing, k)
		}
	}
	for _, k := range rawExtra {
		if !usedExtra[k] {
			extra = append(extra, k)
		}
	}
	sort.Slice(renames, func(i, j int) bool { return renames[i].OldKey < renames[j].OldKey })
	return missing, extra, renames
}

// matchRenames 以值完全一致为证据做一对一的保守重命名匹配。
// 当多个候选值相同无法唯一配对时，不猜测，全部留给缺失/多余结果。
func matchRenames(base, target *Flattened, missing, extra []string) ([]Rename, map[string]bool, map[string]bool) {
	usedMissing := map[string]bool{}
	usedExtra := map[string]bool{}

	// 按值分组，只接受两侧均唯一的值，保证一对一且可解释。
	missingByValue := map[string][]string{}
	for _, k := range missing {
		v := base.Data[k]
		missingByValue[v] = append(missingByValue[v], k)
	}
	extraByValue := map[string][]string{}
	for _, k := range extra {
		v := target.Data[k]
		extraByValue[v] = append(extraByValue[v], k)
	}

	var renames []Rename
	for value, oldKeys := range missingByValue {
		newKeys, ok := extraByValue[value]
		if !ok || len(oldKeys) != 1 || len(newKeys) != 1 {
			continue
		}
		oldKey, newKey := oldKeys[0], newKeys[0]
		renames = append(renames, Rename{OldKey: oldKey, NewKey: newKey, Value: value})
		usedMissing[oldKey] = true
		usedExtra[newKey] = true
	}
	return renames, usedMissing, usedExtra
}

// diffVariables 比较共有键上的消息变量集合，双向报告缺失与多余变量。
func diffVariables(base, target *Flattened) []VarDiff {
	var diffs []VarDiff
	for _, key := range base.Keys {
		baseValue, ok := target.Data[key]
		if !ok {
			continue
		}
		baseVars := ScanVariables(base.Data[key])
		pkgVars := ScanVariables(baseValue)
		missingVars := subtract(baseVars, pkgVars)
		extraVars := subtract(pkgVars, baseVars)
		if len(missingVars) == 0 && len(extraVars) == 0 {
			continue
		}
		diffs = append(diffs, VarDiff{
			Key:      key,
			BaseVars: ensureStrings(baseVars),
			PkgVars:  ensureStrings(pkgVars),
			Missing:  ensureStrings(missingVars),
			Extra:    ensureStrings(extraVars),
		})
	}
	sort.Slice(diffs, func(i, j int) bool { return diffs[i].Key < diffs[j].Key })
	return diffs
}

// diffPlurals 比较共有键上的 plural/selectordinal 结构。
// 既报告与基准之间的分类差异，也报告违反目标语言 CLDR 分类集合的情况；
// 差异仅用于展示，调用方不得据此自动替换字符串。
func diffPlurals(base, target *Flattened, language string) []PluralDiff {
	var diffs []PluralDiff
	allowed := AllowedPluralTags(language)

	for _, key := range base.Keys {
		pkgValue, ok := target.Data[key]
		if !ok {
			continue
		}
		baseRefs := indexPlurals(ScanPlurals(base.Data[key]))
		pkgRefs := indexPlurals(ScanPlurals(pkgValue))

		args := mergeArgNames(baseRefs, pkgRefs)
		for _, arg := range args {
			baseTags := namedPluralTags(baseRefs[arg].Tags)
			pkgTags := namedPluralTags(pkgRefs[arg].Tags)
			missingTags := subtract(baseTags, pkgTags)
			extraTags := subtract(pkgTags, baseTags)

			ruleViolated := false
			for _, tag := range pkgTags {
				if !containsTag(allowed, tag) {
					ruleViolated = true
					break
				}
			}

			if len(missingTags) == 0 && len(extraTags) == 0 && !ruleViolated {
				continue
			}
			diffs = append(diffs, PluralDiff{
				Key:          key,
				ArgName:      arg,
				ExpectedTags: ensureStrings(orderTags(baseTags)),
				ActualTags:   ensureStrings(orderTags(pkgTags)),
				MissingTags:  ensureStrings(orderTags(missingTags)),
				ExtraTags:    ensureStrings(orderTags(extraTags)),
				RuleTags:     allowed,
				RuleViolated: ruleViolated,
			})
		}
	}
	sort.Slice(diffs, func(i, j int) bool {
		if diffs[i].Key == diffs[j].Key {
			return diffs[i].ArgName < diffs[j].ArgName
		}
		return diffs[i].Key < diffs[j].Key
	})
	return diffs
}

func indexPlurals(refs []PluralRef) map[string]PluralRef {
	out := map[string]PluralRef{}
	for _, ref := range refs {
		cur := out[ref.Arg]
		cur.Arg = ref.Arg
		cur.Tags = append(cur.Tags, ref.Tags...)
		out[ref.Arg] = cur
	}
	return out
}

func mergeArgNames(a, b map[string]PluralRef) []string {
	set := map[string]struct{}{}
	for k := range a {
		set[k] = struct{}{}
	}
	for k := range b {
		set[k] = struct{}{}
	}
	return sortedKeys(set)
}

func subtract(a, b []string) []string {
	bset := map[string]struct{}{}
	for _, v := range b {
		bset[v] = struct{}{}
	}
	var out []string
	for _, v := range a {
		if _, ok := bset[v]; !ok {
			out = append(out, v)
		}
	}
	return out
}

// RebuildSummary 用各包独立汇总重建总体汇总。
// 单包重校验后调用本方法即可，保证“修复一个文件只更新相关汇总”。
func RebuildSummary(packages []PackageReport) OverallSummary {
	return buildOverallSummary(packages)
}

func buildOverallSummary(packages []PackageReport) OverallSummary {
	s := OverallSummary{Packages: len(packages)}
	for _, p := range packages {
		if p.ParseError != nil || !p.Summary.ParsedOK {
			s.ParseFailed++
		}
		if !p.Summary.HasAnyIssue && p.ParseError == nil {
			s.PackagesClean++
		}
		s.MissingKeys += p.Summary.MissingKeys
		s.ExtraKeys += p.Summary.ExtraKeys
		s.Renames += p.Summary.Renames
		s.VariableDiffs += p.Summary.VariableDiffs
		s.PluralDiffs += p.Summary.PluralDiffs
	}
	return s
}
