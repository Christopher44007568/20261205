package placeholder

import "testing"

func codes(report *Report) map[string]int {
	out := map[string]int{}
	for _, issue := range report.Issues {
		out[issue.Code]++
	}
	return out
}

func TestVariableMissingAndDuplicate(t *testing.T) {
	source := "Hello ${name}, order {{id}} shipped to ${name}."
	translation := "你好 ${name}，订单已送达 ${name}，单号 {{id}}-{{id}}。"

	report := Check(source, translation)
	c := codes(report)

	if c[VarDuplicate] != 1 {
		t.Fatalf("期望 1 条变量重复，实际 %v", c)
	}
	duplicate := report.Issues[0]
	if duplicate.Name != "id" || duplicate.Line != 1 || duplicate.Column == 0 {
		t.Fatalf("重复变量定位错误: %+v", duplicate)
	}

	missingSource := "Only ${name} and ${count} here"
	missingTranslation := "只有 ${name} 在这里"
	report2 := Check(missingSource, missingTranslation)
	if codes(report2)[VarMissing] != 1 {
		t.Fatalf("期望 1 条变量缺失，实际 %v", codes(report2))
	}
}

func TestLegalReorderIsNotAnIssue(t *testing.T) {
	source := "${a} meets ${b} at ${place}"
	translation := "在 ${place}，${b} 遇见了 ${a}"

	report := Check(source, translation)
	if report.Total != 0 {
		t.Fatalf("合法语序调整不应报错，实际问题: %+v", report.Issues)
	}
	if len(report.OrderChanges) == 0 {
		t.Fatal("期望记录语序调整提示")
	}

	tagSource := "<b>${x}</b> then <i>${y}</i>"
	tagTranslation := "<i>${y}</i> 然后 <b>${x}</b>"
	report2 := Check(tagSource, tagTranslation)
	if report2.Total != 0 {
		t.Fatalf("标签整体换位且层级完整不应报错: %+v", report2.Issues)
	}
}

func TestCrossedNestingIsLocated(t *testing.T) {
	source := "<b>bold <i>both</i> end</b>"
	translation := "<b>加粗 <i>交叉</b></i> 结尾"

	report := Check(source, translation)
	c := codes(report)
	if c[TagNesting] == 0 {
		t.Fatalf("期望报告跨标签嵌套错误，实际 %v", c)
	}
	nesting := report.Issues[0]
	if nesting.RefLine == 0 || nesting.RefColumn == 0 {
		t.Fatalf("嵌套错误必须关联冲突开标签位置: %+v", nesting)
	}
	if nesting.Line != 1 || nesting.Column != 12 {
		t.Fatalf("闭合标签定位错误: %+v", nesting)
	}
}

func TestUnmatchedAndUnclosedTags(t *testing.T) {
	report := Check("plain", "译文 </b> 未开先闭")
	if codes(report)[TagUnmatchedClose] != 1 {
		t.Fatalf("期望孤立闭合标签错误，实际 %v", codes(report))
	}

	report2 := Check("<b><i>nested</i></b>", "<b><i>嵌套</i>")
	if codes(report2)[TagUnclosed] != 1 {
		t.Fatalf("期望未闭合标签错误，实际 %v", codes(report2))
	}
}

func TestTagMissingAndDuplicateAcrossSides(t *testing.T) {
	source := "<a>link</a> and <a>again</a>"
	translation := "<a>链接</a> 然后又一个"
	report := Check(source, translation)
	if codes(report)[TagMissing] != 1 {
		t.Fatalf("期望标签缺失，实际 %v", codes(report))
	}

	report2 := Check("<b>one</b>", "<b>一</b><b>二</b>")
	if codes(report2)[TagDuplicate] != 1 {
		t.Fatalf("期望标签重复，实际 %v", codes(report2))
	}
}

func TestPunctuationPlaceholders(t *testing.T) {
	source := "Loading&hellip; keep waiting &mdash; ready?"
	translation := "加载中，请稍候 &mdash; 准备好了吗？"

	report := Check(source, translation)
	c := codes(report)
	if c[PunctMissing] != 1 {
		t.Fatalf("期望 1 条标点缺失，实际 %v", c)
	}

	report2 := Check("wait ...", "等 …… …")
	if codes(report2)[PunctDuplicate] != 1 {
		t.Fatalf("期望 1 条标点重复，实际 %v", codes(report2))
	}
}

func TestCountsAndLineColumn(t *testing.T) {
	source := "line1 ${a}\nline2 <b>${b}</b>"
	translation := "第一行\n第二行 <b>${b}</b> ${b}"

	report := Check(source, translation)
	c := codes(report)
	if c[VarMissing] != 1 || c[VarDuplicate] != 1 {
		t.Fatalf("变量缺失/重复计数错误: %v", c)
	}
	if report.Counts[CategoryVariable] != 2 {
		t.Fatalf("分类计数错误: %+v", report.Counts)
	}
	for _, issue := range report.Issues {
		if issue.Line == 0 || issue.Column == 0 || issue.Preview == "" {
			t.Fatalf("问题定位信息不完整: %+v", issue)
		}
	}
}

func TestMultilineNestingLinePosition(t *testing.T) {
	translation := "<b>第一行\n<i>第二行</b>\n第三行</i>"
	report := Check("<b>x\n<i>y</i>\nz</b>", translation)
	var nesting *Issue
	for i := range report.Issues {
		if report.Issues[i].Code == TagNesting {
			nesting = &report.Issues[i]
		}
	}
	if nesting == nil {
		t.Fatal("期望跨标签嵌套错误")
	}
	if nesting.Line != 2 {
		t.Fatalf("嵌套闭合标签应在第 2 行，实际 %d", nesting.Line)
	}
	if nesting.RefLine != 2 {
		t.Fatalf("关联开标签也应在第 2 行，实际 %d", nesting.RefLine)
	}
}
