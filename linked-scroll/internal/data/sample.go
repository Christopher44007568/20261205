// Package data builds the sample documents used by the local demo service.
package data

import "linkedscroll/internal/model"

// Catalog returns the four demo documents. Left/right pairs differ in both
// chapter count and total height so every strategy has something to reconcile.
func Catalog() map[string]*model.Document {
	return map[string]*model.Document{
		"alpha": alpha(),
		"beta":  beta(),
		"gamma": gamma(),
		"delta": delta(),
	}
}

func chapter(id, title string, index int, children ...*model.Block) *model.Block {
	for _, child := range children {
		child.Chapter = id
	}
	return &model.Block{ID: id, Kind: model.KindChapter, Title: title, Index: index, Children: children}
}

func para(id, chapterID string, index int, text string) *model.Block {
	return &model.Block{ID: id, Kind: model.KindPara, Chapter: chapterID, Index: index, Text: text}
}

func note(id, chapterID string, index int, text string, refs ...string) *model.Block {
	return &model.Block{ID: id, Kind: model.KindFootnote, Chapter: chapterID, Index: index, Text: text, Refs: refs}
}

func alpha() *model.Document {
	return &model.Document{ID: "alpha", Title: "Alpha · 同步协议纲要", Blocks: []*model.Block{
		chapter("alpha-c1", "第一章 背景", 0,
			para("alpha-c1-p1", "alpha-c1", 0, "Alpha 从分布式一致性的基本问题出发，描述读写两端的时钟差异。"),
			para("alpha-c1-p2", "alpha-c1", 1, "分区后每个分片独立推进，需要额外的协调点来收敛状态。"),
			note("alpha-c1-n1", "alpha-c1", 2, "脚注：逻辑时钟不依赖物理时间，仅保证因果顺序。", "beta-c1-p1")),
		chapter("alpha-c2", "第二章 映射模型", 1,
			para("alpha-c2-p1", "alpha-c2", 0, "章节、段落与偏移比例构成三种互补的同步粒度。"),
			para("alpha-c2-p2", "alpha-c2", 1, "当节点缺少直接对应时，回退到最近的共同祖先节点。")),
		chapter("alpha-c3", "第三章 容错", 2,
			para("alpha-c3-p1", "alpha-c3", 0, "迟到结果必须携带生成纪元，才能判断是否仍属于当前条件。"),
			para("alpha-c3-p2", "alpha-c3", 1, "折叠段落会改变可见高度，映射表随之重建。"),
			note("alpha-c3-n1", "alpha-c3", 2, "脚注：取消的请求不再写入业务状态，只留下审计轨迹。")),
	}}
}

func beta() *model.Document {
	return &model.Document{ID: "beta", Title: "Beta · 工程实现手册", Blocks: []*model.Block{
		chapter("beta-c1", "Chapter 1 Overview", 0,
			para("beta-c1-p1", "beta-c1", 0, "Beta expands each Alpha idea into concrete engineering steps."),
			para("beta-c1-p2", "beta-c1", 1, "The scroll controller keeps two panes aligned through a mapping table."),
			para("beta-c1-p3", "beta-c1", 2, "Requests are scoped by session, so concurrent clients never share state."),
			note("beta-c1-n1", "beta-c1", 3, "Footnote: every table records strategy and collapsed block ids.", "alpha-c1-n1")),
		chapter("beta-c2", "Chapter 2 Alignment", 1,
			para("beta-c2-p1", "beta-c2", 0, "Chapter alignment maps headings first, then interpolates inside them."),
			para("beta-c2-p2", "beta-c2", 1, "Paragraph alignment pairs leaf blocks in document order."),
			para("beta-c2-p3", "beta-c2", 2, "Offset alignment uses a pure content-height ratio."),
			para("beta-c2-p4", "beta-c2", 3, "Switching strategy rebuilds the whole mapping from scratch.")),
		chapter("beta-c3", "Chapter 3 Cancellation", 2,
			para("beta-c3-p1", "beta-c3", 0, "A new condition bumps the epoch and cancels in-flight work."),
			para("beta-c3-p2", "beta-c3", 1, "Late results are quarantined behind the dependency boundary.")),
		chapter("beta-c4", "Chapter 4 Observability", 3,
			para("beta-c4-p1", "beta-c4", 0, "Every skip reason is retained for post-mortem inspection."),
			para("beta-c4-p2", "beta-c4", 1, "Trace entries link a request id to its epoch and decision."),
			note("beta-c4-n1", "beta-c4", 2, "Footnote: traces are append-only per session.", "alpha-c3-n1")),
	}}
}

func gamma() *model.Document {
	return &model.Document{ID: "gamma", Title: "Gamma · 术语速查", Blocks: []*model.Block{
		chapter("gamma-c1", "一、核心概念", 0,
			para("gamma-c1-p1", "gamma-c1", 0, "共同节点：两侧文档都可见的最近章节。"),
			para("gamma-c1-p2", "gamma-c1", 1, "依赖边界：迟到结果可安全落地的最早纪元。")),
		chapter("gamma-c2", "二、策略说明", 1,
			para("gamma-c2-p1", "gamma-c2", 0, "章节策略适合结构相近的文档对照阅读。"),
			para("gamma-c2-p2", "gamma-c2", 1, "段落策略适合逐句校订。"),
			para("gamma-c2-p3", "gamma-c2", 2, "偏移策略只保证阅读位置比例，不保证语义对应。")),
	}}
}

func delta() *model.Document {
	return &model.Document{ID: "delta", Title: "Delta · Release Notes", Blocks: []*model.Block{
		chapter("delta-c1", "Release 1", 0,
			para("delta-c1-p1", "delta-c1", 0, "Introduced split-pane linked scrolling with pause support."),
			para("delta-c1-p2", "delta-c1", 1, "Search highlights resolve through the active mapping first."),
			note("delta-c1-n1", "delta-c1", 2, "Footnote: footnote jumps never land on hidden content.", "gamma-c1-p2")),
		chapter("delta-c2", "Release 2", 1,
			para("delta-c2-p1", "delta-c2", 0, "Collapsing a paragraph triggers nearest-common-node fallback."),
			para("delta-c2-p2", "delta-c2", 1, "Late search results report their dependency boundary."),
			para("delta-c2-p3", "delta-c2", 2, "Strategy switches rebuild pairs and cancel stale requests."),
			para("delta-c2-p4", "delta-c2", 3, "The trace panel exposes cancellation tracks and skip reasons."),
			note("delta-c2-n1", "delta-c2", 4, "Footnote: pause freezes the other pane in place.", "alpha-c2-p2")),
	}}
}
