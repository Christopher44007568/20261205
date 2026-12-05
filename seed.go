package main

import (
	"fmt"
	"html"
	"strings"
)

var supportedLanguages = []Language{
	{Code: "zh", Label: "简体中文", Native: "中文", Direction: "ltr"},
	{Code: "en", Label: "English", Native: "English", Direction: "ltr"},
	{Code: "ja", Label: "日本語", Native: "日本語", Direction: "ltr"},
}

type sectionSeed struct {
	Key     string
	Concept string
	ZH      string
	EN      string
	JA      string
}

var sectionSeeds = []sectionSeed{
	{Key: "overview", Concept: "overview", ZH: "概览", EN: "Overview", JA: "概要"},
	{Key: "quickstart", Concept: "quickstart", ZH: "快速开始", EN: "Quick start", JA: "クイックスタート"},
	{Key: "configuration", Concept: "configuration", ZH: "配置", EN: "Configuration", JA: "設定"},
	{Key: "authentication", Concept: "authentication", ZH: "身份验证", EN: "Authentication", JA: "認証"},
	{Key: "deployment", Concept: "deployment", ZH: "部署指南", EN: "Deployment", JA: "デプロイ"},
	{Key: "troubleshooting", Concept: "troubleshooting", ZH: "问题排查", EN: "Troubleshooting", JA: "トラブルシューティング"},
	{Key: "backup", Concept: "backup-restore", ZH: "备份与恢复", EN: "Backup & restore", JA: "バックアップと復元"},
	{Key: "release", Concept: "release-notes", ZH: "发布说明", EN: "Release notes", JA: "リリースノート"},
}

var summaryCopy = map[string]map[string]string{
	"overview": {
		"zh": "用一套稳定概念 ID 将不同语言的章节连接起来。标题可以翻译和改写，链接始终指向同一个概念。",
		"en": "Connect translated chapters with one stable concept ID. Titles can change freely while every link resolves to the same concept.",
		"ja": "安定した概念 ID で各言語の章を接続します。見出しが変わっても、リンクは同じ概念を指します。",
	},
	"quickstart": {
		"zh": "启动本地预览，随后为章节分配概念 ID。锚点会在发布时自动生成，不依赖当前标题。",
		"en": "Start the local preview, then assign concept IDs to chapters. Anchors are generated at publish time without reading the title.",
		"ja": "ローカルプレビューを起動し、章に概念 ID を割り当てます。アンカーは見出しに依存せず公開時に生成されます。",
	},
	"configuration": {
		"zh": "在文档配置中声明语言版本与概念映射。未知锚点会进入待处理队列，不会被相近标题自动接管。",
		"en": "Declare language versions and concept mappings in the docs config. Unknown anchors enter a review queue instead of matching a similar title.",
		"ja": "ドキュメント設定で言語版と概念マッピングを宣言します。不明なアンカーは類似見出しに自動接続されず、保留キューに入ります。",
	},
	"authentication": {
		"zh": "请求代理使用只读模拟凭据拉取文档目录。载荷中同时返回是否可直接渲染和明确状态码。",
		"en": "The request proxy uses read-only mock credentials to fetch the document catalog. The payload includes renderability and an explicit status code.",
		"ja": "リクエストプロキシは読み取り専用のモック認証情報でカタログを取得します。ペイロードには描画可否と明示的なステータスが含まれます。",
	},
	"deployment": {
		"zh": "发布前校验每个语言版本。重复概念 ID 和空概念 ID 都会阻止发布，并定位到具体章节。",
		"en": "Validate every language version before publishing. Duplicate and missing concept IDs block the release and identify the exact chapter.",
		"ja": "公開前に各言語版を検証します。概念 ID の重複や欠落は公開を停止し、該当する章を特定します。",
	},
	"troubleshooting": {
		"zh": "从旧链接来源开始排查，不要用标题猜测目标。修复后保留原 URL、来源和访问上下文。",
		"en": "Debug from the original link source instead of guessing by title. Repairs preserve the original URL and source context.",
		"ja": "見出しで推測せず、元のリンク情報から調査します。修復後も元の URL と参照元を保持します。",
	},
	"backup": {
		"zh": "章节删除后，受影响的链接会进入待处理状态。系统只保留概念关系，不会落到标题相近的其他章节。",
		"en": "When a chapter is removed, affected links become pending. The system keeps the concept relationship and never falls through to a lookalike title.",
		"ja": "章を削除すると、影響を受けるリンクは保留状態になります。概念の関係だけを保持し、似た見出しへ自動遷移しません。",
	},
	"release": {
		"zh": "每次发布都会生成稳定的概念清单。切换语言时，阅读位置按概念映射而不是按标题或行号恢复。",
		"en": "Every release produces a stable concept manifest. Language switches restore reading position by concept, not by title or line number.",
		"ja": "公開ごとに安定した概念マニフェストを生成します。言語切替時の位置は見出しや行番号ではなく概念で復元されます。",
	},
}

var conceptNotes = map[string]string{
	"zh": "锚点由概念 ID 生成，标题可以随时改写。",
	"en": "The anchor comes from the concept ID, so the title can change independently.",
	"ja": "アンカーは概念 ID から生成され、見出しは自由に変更できます。",
}

var keyPointLabels = map[string]string{"zh": "本章要点", "en": "Key points", "ja": "ポイント"}

var keyPoints = map[string]map[string][]string{
	"zh": {
		"overview":        {"概念 ID 是跨语言章节的唯一连接键", "页内锚点固定为 #concept- 前缀", "标题变更不生成新的公开链接"},
		"quickstart":      {"先完成概念映射，再执行发布校验", "预览与发布使用同一份模拟载荷", "可直接渲染的 HTML 随章节返回"},
		"configuration":   {"旧锚点必须显式映射", "无法解析时进入待处理队列", "禁止使用标题相似度兜底"},
		"authentication":  {"代理状态和载荷状态分开返回", "5xx 不返回半成品渲染载荷", "保留 requestId 便于排查"},
		"deployment":      {"重复 ID 阻止发布", "缺失 ID 阻止发布", "通过后才生成概念清单"},
		"troubleshooting": {"修复时保留旧 URL 来源", "重映射只改变目标概念", "审计记录包含修复时间"},
		"backup":          {"删除章节会解除链接解析", "受影响链接标记为待处理", "不会按标题就近匹配"},
		"release":         {"语言切换按概念恢复位置", "同一概念共享同一锚点", "标题和概念 ID 完全分离"},
	},
	"en": {
		"overview":        {"Concept IDs connect every language version", "Page anchors always use the concept- prefix", "Title edits never create new public links"},
		"quickstart":      {"Resolve concepts before running release checks", "Preview and publish consume the same payload", "Renderable HTML ships with every chapter"},
		"configuration":   {"Legacy anchors must be mapped explicitly", "Unresolved targets enter a pending queue", "Title similarity is never used as a fallback"},
		"authentication":  {"Proxy status is separate from payload status", "5xx responses never expose partial documents", "requestId is retained for debugging"},
		"deployment":      {"Duplicate IDs block publication", "Missing IDs block publication", "A concept manifest is emitted only after validation"},
		"troubleshooting": {"Repairs retain the old URL source", "Remapping only changes the target concept", "The audit trail records repair time"},
		"backup":          {"Deleting a chapter breaks its link resolution", "Affected links are marked pending", "Nearby titles are never substituted"},
		"release":         {"Language switches restore position by concept", "The same concept shares one anchor", "Titles and concept IDs stay fully separate"},
	},
	"ja": {
		"overview":        {"概念 ID が全言語版をつなぎます", "ページ内アンカーは concept- 接頭辞を使用", "見出し変更で公開リンクは増えません"},
		"quickstart":      {"概念マッピング後に公開検証を実行", "プレビューと公開は同じペイロードを使用", "描画可能な HTML を章ごとに返します"},
		"configuration":   {"旧アンカーは明示的にマッピング", "未解決の対象は保留キューへ", "見出しの類似度で補完しません"},
		"authentication":  {"プロキシ状態とペイロード状態を分けて返す", "5xx では部分ドキュメントを返さない", "requestId を調査用に保持"},
		"deployment":      {"ID の重複は公開を停止", "ID の欠落は公開を停止", "検証後に概念マニフェストを生成"},
		"troubleshooting": {"修復時は元 URL と参照元を保持", "再マッピングは対象概念だけを変更", "監査記録に修復時刻を保存"},
		"backup":          {"章の削除でリンク解決が解除", "影響リンクは保留状態に移行", "近い見出しへ自動遷移しません"},
		"release":         {"言語切替は概念で位置を復元", "同じ概念は同じアンカーを共有", "見出しと概念 ID は完全に分離"},
	},
}

var snippets = map[string]string{
	"quickstart":      "anchorctl concepts --check\nanchorctl preview --language zh\nanchorctl publish --dry-run",
	"configuration":   "concepts:\n  quickstart:\n    zh: 快速开始\n    en: Quick start\n    ja: クイックスタート\nanchors:\n  pattern: \"concept-{concept_id}\"",
	"authentication":  "GET /api/proxy/documents\nx-mock-credential: read-only\n\nHTTP/1.1 200 OK\nX-Proxy-Status: ok",
	"deployment":      "$ anchorctl publish\n✓ concept IDs unique\n✓ no missing IDs\n✓ 38 legacy links resolved",
	"troubleshooting": "anchorctl links inspect lnk-104\nstatus: dangling\nsource: \"2023 导航缓存 · 帮助中心\"\naction: map to an explicit concept",
	"backup":          "anchorctl section delete sec-zh-backup\n→ 3 links moved to pending\n→ similar-title fallback: disabled",
	"release":         "concept-manifest.v1\n  overview\n  quickstart\n  configuration\n  authentication",
}

func makeSection(lang string, seed sectionSeed) Section {
	conceptID := seed.Concept
	if lang == "zh" && seed.Key == "backup" {
		conceptID = "configuration"
	}
	if lang == "zh" && seed.Key == "release" {
		conceptID = ""
	}
	title := seed.EN
	if lang == "zh" {
		title = seed.ZH
	} else if lang == "ja" {
		title = seed.JA
	}
	return Section{
		ID:        "sec-" + lang + "-" + seed.Key,
		ConceptID: conceptID,
		Title:     title,
		Anchor:    anchorForConcept(conceptID),
		Summary:   summaryCopy[seed.Key][lang],
		HTML:      renderSectionHTML(lang, seed.Key),
	}
}

func renderSectionHTML(lang, key string) string {
	points := keyPoints[lang][key]
	var list strings.Builder
	for _, point := range points {
		fmt.Fprintf(&list, "<li>%s</li>", html.EscapeString(point))
	}
	code := ""
	if snippet, ok := snippets[key]; ok {
		code = fmt.Sprintf("<pre><code>%s</code></pre>", html.EscapeString(snippet))
	}
	return fmt.Sprintf(
		`<p class="doc-lead">%s</p><div class="anchor-note"><span class="anchor-note-mark">#</span><p>%s</p></div><h3>%s</h3><ul class="doc-points">%s</ul>%s`,
		html.EscapeString(summaryCopy[key][lang]),
		html.EscapeString(conceptNotes[lang]),
		keyPointLabels[lang],
		list.String(),
		code,
	)
}

func seedDocuments() map[string]DocumentVersion {
	documents := make(map[string]DocumentVersion, len(supportedLanguages))
	for _, language := range supportedLanguages {
		sections := make([]Section, 0, len(sectionSeeds))
		for _, seed := range sectionSeeds {
			sections = append(sections, makeSection(language.Code, seed))
		}
		documents[language.Code] = DocumentVersion{Language: language.Code, Sections: sections}
	}
	return documents
}

func seedLinks() []Link {
	return []Link{
		{ID: "lnk-101", OldAnchor: "getting-started", FullPath: "/docs/zh/getting-started", Source: "官网顶部导航 · 2023 缓存", Language: "zh", TargetConcept: "quickstart", Status: "resolved"},
		{ID: "lnk-102", OldAnchor: "install", FullPath: "/docs/en/install", Source: "SDK README · v1.8", Language: "en", TargetConcept: "quickstart", Status: "resolved"},
		{ID: "lnk-103", OldAnchor: "setup", FullPath: "/docs/ja/setup", Source: "導入ガイド · 印刷版", Language: "ja", TargetConcept: "configuration", Status: "resolved"},
		{ID: "lnk-104", OldAnchor: "install-guide", FullPath: "/docs/zh/install-guide", Source: "帮助中心侧栏 · 2022 存档", Language: "zh", Status: "dangling"},
		{ID: "lnk-105", OldAnchor: "deploy-old", FullPath: "/docs/en/deploy-old", Source: "SDK 文档 · v2.4", Language: "en", Status: "dangling"},
		{ID: "lnk-106", OldAnchor: "release-notes-v1", FullPath: "/docs/zh/release-notes-v1", Source: "版本公告邮件 · 2024-06", Language: "zh", TargetConcept: "release-notes", Status: "pending"},
		{ID: "lnk-107", OldAnchor: "backup", FullPath: "/docs/en/backup", Source: "运维手册 · PDF 附录", Language: "en", TargetConcept: "backup-restore", Status: "resolved"},
		{ID: "lnk-108", OldAnchor: "auth-token", FullPath: "/docs/ja/auth-token", Source: "API 示例 · 旧仓库", Language: "ja", TargetConcept: "authentication", Status: "resolved"},
	}
}
