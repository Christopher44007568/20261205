package placeholder

func checkPunctuation(report *Report, src, tr []Token, sourceText, trText string) {
	srcPunct := groupByName(filterByKind(src, KindPunct))
	trPunct := groupByName(filterByKind(tr, KindPunct))

	for _, name := range sortedNames(srcPunct) {
		srcCount, trCount := len(srcPunct[name]), len(trPunct[name])
		if trCount < srcCount {
			ref := srcPunct[name][trCount]
			appendIssue(report, sourceText, Issue{
				Code: PunctMissing, Category: CategoryPunct, Severity: "error", Side: "translation",
				Name:    name,
				Message: "标点占位符 " + ref.Raw + " 在译文中缺失（源文 " + itoa(srcCount) + " 处，译文 " + itoa(trCount) + " 处）",
				Start:   ref.Start, End: ref.End, Line: ref.Line, Column: ref.Column,
			})
		}
	}

	for _, name := range sortedNames(trPunct) {
		srcCount, trCount := len(srcPunct[name]), len(trPunct[name])
		if trCount > srcCount {
			extra := trPunct[name][srcCount]
			appendIssue(report, trText, Issue{
				Code: PunctDuplicate, Category: CategoryPunct, Severity: "error", Side: "translation",
				Name:    name,
				Message: "标点占位符 " + extra.Raw + " 在译文中重复（源文 " + itoa(srcCount) + " 处，译文 " + itoa(trCount) + " 处）",
				Start:   extra.Start, End: extra.End, Line: extra.Line, Column: extra.Column,
			})
		}
	}
}
