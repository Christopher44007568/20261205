package placeholder

// validateNesting 检查单段文本内部的标签层级，定位跨标签嵌套、孤立闭合与未闭合标签。
func validateNesting(text string, tokens []Token, side string) []Issue {
	issues := make([]Issue, 0)
	stack := make([]Token, 0)

	for _, token := range tokens {
		switch token.Kind {
		case KindTagOpen:
			stack = append(stack, token)
		case KindTagSelf:
			continue
		case KindTagClose:
			if len(stack) == 0 {
				issues = append(issues, makeIssue(TagUnmatchedClose, side,
					"闭合标签 </"+token.Name+"> 没有对应的开标签", token, text, nil))
				continue
			}
			top := stack[len(stack)-1]
			if top.Name == token.Name {
				stack = stack[:len(stack)-1]
				continue
			}
			// 跨标签嵌套错误：先精确指出当前闭合标签与栈顶开标签冲突。
			issues = append(issues, makeIssue(TagNesting, side,
				"标签层级被破坏：</"+token.Name+"> 与未闭合的 <"+top.Name+"> 交叉嵌套", token, text, &top))
			// 尝试在栈内寻找同名开标签，弹出其上的未闭合标签。
			matched := -1
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].Name == token.Name {
					matched = i
					break
				}
			}
			if matched >= 0 {
				for i := len(stack) - 1; i > matched; i-- {
					open := stack[i]
					issues = append(issues, makeIssue(TagNesting, side,
						"开标签 <"+open.Name+"> 在错误的闭合标签 </"+token.Name+"> 之前未闭合", open, text, &token))
				}
				stack = stack[:matched]
			}
		}
	}

	for _, open := range stack {
		issues = append(issues, makeIssue(TagUnclosed, side,
			"开标签 <"+open.Name+"> 缺少闭合标签 </"+open.Name+">", open, text, nil))
	}
	return issues
}

func makeIssue(code, side, message string, token Token, text string, ref *Token) Issue {
	issue := Issue{
		Code: code, Category: CategoryTag, Severity: "error", Side: side,
		Name: token.Name, Message: message,
		Start: token.Start, End: token.End, Line: token.Line, Column: token.Column,
	}
	if ref != nil {
		issue.RefStart = ref.Start
		issue.RefLine = ref.Line
		issue.RefColumn = ref.Column
	}
	issue.Preview = previewAt(text, token.Start, token.End)
	return issue
}

func checkTags(report *Report, src, tr []Token, sourceText, trText string) {
	report.Issues = append(report.Issues, validateNesting(sourceText, src, "source")...)
	report.Issues = append(report.Issues, validateNesting(trText, tr, "translation")...)

	// 两侧都合法时再比较结构：缺标签 / 多标签 / 合法顺序调整。
	srcTags := structuralTags(src)
	trTags := structuralTags(tr)
	srcGroup := groupByName(srcTags)
	trGroup := groupByName(trTags)

	for _, name := range sortedNames(srcGroup) {
		srcCount, trCount := len(srcGroup[name]), len(trGroup[name])
		if trCount < srcCount {
			missing := srcGroup[name][trCount]
			appendIssue(report, sourceText, Issue{
				Code: TagMissing, Category: CategoryTag, Severity: "error", Side: "translation",
				Name:    name,
				Message: "标签 <" + name + "> 在译文中缺失（源文 " + itoa(srcCount) + " 组，译文 " + itoa(trCount) + " 组）",
				Start:   missing.Start, End: missing.End, Line: missing.Line, Column: missing.Column,
			})
		}
	}
	for _, name := range sortedNames(trGroup) {
		srcCount, trCount := len(srcGroup[name]), len(trGroup[name])
		if trCount > srcCount {
			extra := trGroup[name][srcCount]
			appendIssue(report, trText, Issue{
				Code: TagDuplicate, Category: CategoryTag, Severity: "error", Side: "translation",
				Name:    name,
				Message: "标签 <" + name + "> 在译文中重复出现（源文 " + itoa(srcCount) + " 组，译文 " + itoa(trCount) + " 组）",
				Start:   extra.Start, End: extra.End, Line: extra.Line, Column: extra.Column,
			})
		}
	}

	// 标签顺序变化：两侧数量一致且内部层级合法，只提示不报错。
	if len(srcTags) == len(trTags) && len(srcTags) > 0 && !hasTagError(report) {
		for i := range srcTags {
			if srcTags[i].Name != trTags[i].Name {
				report.OrderChanges = append(report.OrderChanges, OrderChange{
					Kind: "tag", Name: srcTags[i].Name, From: i + 1, To: indexOfName(trTags, srcTags[i].Name) + 1,
					Message: "标签 <" + srcTags[i].Name + "> 的位置由第 " + itoa(i+1) + " 位调整为第 " + itoa(indexOfName(trTags, srcTags[i].Name)+1) + " 位，标签层级保持完整，属于合法语序调整",
				})
			}
		}
	}
}

func structuralTags(tokens []Token) []Token {
	out := make([]Token, 0)
	for _, token := range tokens {
		if token.Kind == KindTagOpen || token.Kind == KindTagClose {
			out = append(out, token)
		}
	}
	return out
}

func hasTagError(report *Report) bool {
	for _, issue := range report.Issues {
		if issue.Category == CategoryTag {
			return true
		}
	}
	return false
}
