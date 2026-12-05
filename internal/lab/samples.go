package lab

func seedLocales() []Locale {
	return []Locale{
		{ID: "zh-CN", Label: "简体中文", Tag: "zh-CN", Reading: "横排"},
		{ID: "en", Label: "English", Tag: "en", Reading: "横排"},
		{ID: "de", Label: "Deutsch", Tag: "de", Reading: "横排"},
		{ID: "ja", Label: "日本語", Tag: "ja", Reading: "横排"},
		{ID: "ru", Label: "Русский", Tag: "ru", Reading: "横排"},
	}
}

const fixtureBaseStyle = `
:root { color-scheme: light; }
* { box-sizing: border-box; }
body {
  margin: 0; padding: 10px; min-height: 100vh;
  font-family: Inter, "Noto Sans SC", system-ui, sans-serif;
  color: #172033; background: #f1f4f8;
}
.fixture { width: 100%; }
button, input, select { font: inherit; }
.btn {
  display: inline-flex; align-items: center; justify-content: center;
  min-height: 2.5rem; padding: 0 .85rem; border: 1px solid #c9d2e0;
  border-radius: .6rem; background: #fff; color: #25324a; cursor: pointer;
}
.btn.primary { border-color: #1859c9; background: #1859c9; color: #fff; }
.btn.danger { border-color: #c73b46; color: #b51f2d; }
.meta { color: #5f6b80; font-size: .8rem; }
`

func seedSamples() (map[string]Sample, []string) {
	order := []string{"account-card", "overlap-toolbar", "blocked-action", "scroll-policy", "healthy-badge"}
	samples := map[string]Sample{
		"account-card": newSample(
			"account-card",
			"账户设置卡片",
			"长标题与三枚操作按钮在窄屏下收缩；定位文本截断。",
			`<section class="fixture account-card">
  <header class="card-head">
    <div class="heading-copy">
      <h2 class="card-title">{{copy:account.title}}</h2>
      <p class="card-subtitle">{{copy:account.subtitle}}</p>
    </div>
    <span class="plan-chip">{{copy:account.plan}}</span>
  </header>
  <dl class="account-meta">
    <div><dt>{{copy:account.owner}}</dt><dd>{{copy:account.owner_value}}</dd></div>
    <div><dt>{{copy:account.region}}</dt><dd>{{copy:account.region_value}}</dd></div>
    <div><dt>{{copy:account.billing}}</dt><dd>{{copy:account.billing_value}}</dd></div>
  </dl>
  <div class="card-actions">
    <button class="btn primary" data-action="save-account">{{copy:action.save}}</button>
    <button class="btn" data-action="cancel-account">{{copy:action.cancel}}</button>
    <button class="btn danger" data-action="close-account">{{copy:account.close}}</button>
  </div>
</section>`,
			`.account-card { padding: 1rem; border-radius: 1rem; background: #fff; box-shadow: 0 .5rem 1.5rem rgba(23,32,51,.08); }
.card-head { display: flex; align-items: flex-start; gap: .5rem; }
.heading-copy { min-width: 0; flex: 1; }
.card-title { margin: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; font-size: 1.15rem; }
.card-subtitle { margin: .35rem 0 0; color: #5f6b80; font-size: .8rem; }
.plan-chip { flex: none; max-width: 5.5rem; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; border-radius: 999px; padding: .3rem .55rem; background: #e8f0ff; color: #1859c9; font-size: .72rem; }
.account-meta { display: grid; gap: .55rem; margin: 1rem 0; }
.account-meta div { display: flex; justify-content: space-between; gap: .5rem; min-width: 0; }
.account-meta dt { color: #667288; font-size: .75rem; }
.account-meta dd { margin: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; font-size: .8rem; text-align: right; }
.card-actions { display: flex; gap: .45rem; overflow: hidden; }
.card-actions .btn { flex: 1 1 0; min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; padding-inline: .45rem; }`,
		),
		"overlap-toolbar": newSample(
			"overlap-toolbar",
			"发布工具条",
			"预览按钮使用负边距，与发布按钮的可操作区域交叠。",
			`<section class="fixture composer">
  <h2 class="composer-title">{{copy:composer.title}}</h2>
  <p class="meta">{{copy:composer.hint}}</p>
  <div class="toolbar">
    <button class="btn primary publish" data-action="publish">{{copy:action.publish}}</button>
    <button class="btn preview" data-action="preview">{{copy:action.preview}}</button>
    <span class="shortcut">{{copy:shortcut.submit}}</span>
  </div>
</section>`,
			`.composer { padding: 1rem; border-radius: 1rem; background: #fff; }
.composer-title { margin: 0 0 .35rem; font-size: 1.05rem; }
.toolbar { display: flex; align-items: center; margin-top: 1.2rem; overflow: hidden; }
.publish { flex: 0 1 auto; min-width: 0; }
.preview { flex: 0 0 auto; margin-left: -2.4rem; position: relative; z-index: 2; }
.shortcut { margin-left: auto; color: #69758a; font-size: .7rem; white-space: nowrap; }`,
		),
		"blocked-action": newSample(
			"blocked-action",
			"媒体播放行",
			"状态浮层覆盖播放按钮中心；定位不可点击。",
			`<section class="fixture media-row">
  <div class="media-copy">
    <h2>{{copy:media.title}}</h2>
    <p class="meta">{{copy:media.message}}</p>
  </div>
  <div class="play-wrap">
    <button class="btn primary play" data-action="play-media" aria-label="{{copy:media.play}}">{{copy:media.play}}</button>
    <span class="status-cover">{{copy:status.sync}}</span>
  </div>
</section>`,
			`.media-row { display: flex; align-items: center; justify-content: space-between; gap: .65rem; padding: 1rem; border-radius: 1rem; background: #fff; }
.media-copy { min-width: 0; }
.media-copy h2 { margin: 0 0 .35rem; font-size: 1rem; overflow-wrap: anywhere; }
.play-wrap { position: relative; flex: 0 0 auto; }
.play { min-width: 5rem; }
.status-cover { position: absolute; inset: .2rem 0; display: grid; place-items: center; border-radius: .6rem; background: rgba(23,32,51,.72); color: #fff; font-size: .72rem; }`,
		),
		"scroll-policy": newSample(
			"scroll-policy",
			"条款滚动面板",
			"200% 字体下出现真实滚动，应解释为非误报。",
			`<section class="fixture policy">
  <h2>{{copy:policy.title}}</h2>
  <div class="policy-scroll" data-scroll-region>
    <p>{{copy:policy.body}}</p>
    <p>{{copy:policy.body}}</p>
    <p>{{copy:policy.body}}</p>
  </div>
  <button class="btn" data-action="ack-policy">{{copy:policy.ack}}</button>
</section>`,
			`.policy { padding: 1rem; border-radius: 1rem; background: #fff; }
.policy h2 { margin: 0 0 .6rem; font-size: 1rem; }
.policy-scroll { max-height: 8.5rem; overflow-y: auto; padding-right: .3rem; color: #3b465b; font-size: .82rem; }
.policy-scroll p { margin: 0 0 .7rem; line-height: 1.45; }
.policy .btn { margin-top: .8rem; width: 100%; }`,
		),
		"healthy-badge": newSample(
			"healthy-badge",
			"状态徽章",
			"可换行的正常文本与按钮，作为健康对照。",
			`<section class="fixture badge-card">
  <div class="badge-row">
    <span class="status-dot" aria-hidden="true"></span>
    <h2>{{copy:status.title}}</h2>
  </div>
  <p>{{copy:status.detail}}</p>
  <div class="badge-actions">
    <button class="btn primary" data-action="refresh-status">{{copy:status.sync}}</button>
    <button class="btn" data-action="status-help">{{copy:action.help}}</button>
  </div>
</section>`,
			`.badge-card { padding: 1rem; border-radius: 1rem; background: #fff; }
.badge-row { display: flex; align-items: center; gap: .5rem; }
.badge-row h2 { margin: 0; font-size: 1rem; overflow-wrap: anywhere; }
.status-dot { width: .7rem; height: .7rem; border-radius: 50%; background: #168a53; flex: none; }
.badge-card p { margin: .65rem 0 1rem; color: #526076; font-size: .82rem; line-height: 1.45; overflow-wrap: anywhere; }
.badge-actions { display: flex; flex-wrap: wrap; gap: .5rem; }`,
		),
	}
	for _, id := range order {
		s := samples[id]
		s.ContentHash = hashContent(s.HTML)
		samples[id] = s
	}
	return samples, order
}

func newSample(id, name, description, html, style string) Sample {
	return Sample{
		ID:          id,
		Name:        name,
		Description: description,
		HTML:        html,
		Style:       fixtureBaseStyle + "\n" + style,
		Revision:    1,
		ContentHash: hashContent(html),
	}
}
