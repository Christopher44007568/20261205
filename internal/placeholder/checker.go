package placeholder

import "sort"

// Check 比较源文与译文的占位符语义，返回问题列表与合法语序调整提示。
func Check(source, translation string) *Report {
	srcTokens := Scan(source)
	trTokens := Scan(translation)

	report := &Report{
		SourceTokens:      srcTokens,
		TranslationTokens: trTokens,
		Counts:            map[string]int{},
	}

	checkVariables(report, srcTokens, trTokens, source, translation)
	checkTags(report, srcTokens, trTokens, source, translation)
	checkPunctuation(report, srcTokens, trTokens, source, translation)

	report.Total = len(report.Issues)
	for _, issue := range report.Issues {
		report.Counts[issue.Category]++
	}
	return report
}

func filterByKind(tokens []Token, kind Kind) []Token {
	out := make([]Token, 0)
	for _, token := range tokens {
		if token.Kind == kind {
			out = append(out, token)
		}
	}
	return out
}

func previewAt(text string, start, end int) string {
	const radius = 12
	lo, hi := start-radius, end+radius
	if lo < 0 {
		lo = 0
	}
	if hi > len(text) {
		hi = len(text)
	}
	return text[lo:hi]
}

func appendIssue(report *Report, text string, issue Issue) {
	issue.Preview = previewAt(text, issue.Start, issue.End)
	report.Issues = append(report.Issues, issue)
}

func groupByName(tokens []Token) map[string][]Token {
	grouped := map[string][]Token{}
	for _, token := range tokens {
		grouped[token.Name] = append(grouped[token.Name], token)
	}
	return grouped
}

func sortedNames(grouped map[string][]Token) []string {
	names := make([]string, 0, len(grouped))
	for name := range grouped {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func checkVariables(report *Report, src, tr []Token, sourceText, trText string) {
	srcVars := groupByName(filterByKind(src, KindVariable))
	trVars := groupByName(filterByKind(tr, KindVariable))

	// 缺失：源文存在但译文次数不足。
	for _, name := range sortedNames(srcVars) {
		srcCount := len(srcVars[name])
		trCount := len(trVars[name])
		if trCount >= srcCount {
			continue
		}
		ref := srcVars[name][trCount]
		appendIssue(report, sourceText, Issue{
			Code:     VarMissing,
			Category: CategoryVariable,
			Severity: "error",
			Side:     "translation",
			Name:     name,
			Message:  "变量 " + name + " 在译文中缺失（源文 " + itoa(srcCount) + " 次，译文 " + itoa(trCount) + " 次）",
			Start:    ref.Start, End: ref.End, Line: ref.Line, Column: ref.Column,
			Preview: sourceText,
		})
	}

	// 重复：译文次数多于源文，或译文出现源文没有的变量。
	for _, name := range sortedNames(trVars) {
		srcCount := len(srcVars[name])
		trCount := len(trVars[name])
		if trCount <= srcCount {
			continue
		}
		extra := trVars[name][srcCount]
		message := "变量 " + name + " 在译文中重复（源文 " + itoa(srcCount) + " 次，译文 " + itoa(trCount) + " 次）"
		if srcCount == 0 {
			message = "变量 " + name + " 在源文中不存在，译文不得新增"
		}
		appendIssue(report, trText, Issue{
			Code:     VarDuplicate,
			Category: CategoryVariable,
			Severity: "error",
			Side:     "translation",
			Name:     name,
			Message:  message,
			Start:    extra.Start, End: extra.End, Line: extra.Line, Column: extra.Column,
			Preview: trText,
		})
	}

	// 合法语序调整：同名变量集合一致但出现顺序不同，仅提示不报错。
	srcOrder := filterByKind(src, KindVariable)
	trOrder := filterByKind(tr, KindVariable)
	if len(srcOrder) == len(trOrder) && len(srcOrder) > 0 {
		for i := range srcOrder {
			if srcOrder[i].Name != trOrder[i].Name {
				report.OrderChanges = append(report.OrderChanges, OrderChange{
					Kind: string(KindVariable), Name: srcOrder[i].Name, From: i + 1, To: indexOfName(trOrder, srcOrder[i].Name) + 1,
					Message: "变量 " + srcOrder[i].Name + " 的出现位置由第 " + itoa(i+1) + " 位调整为第 " + itoa(indexOfName(trOrder, srcOrder[i].Name)+1) + " 位，属于合法语序调整",
				})
			}
		}
	}
}

func indexOfName(tokens []Token, name string) int {
	for i, token := range tokens {
		if token.Name == name {
			return i
		}
	}
	return -1
}
