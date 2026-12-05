# 多层容器卡片编排器（Container Query Card Orchestrator）

支持多层父容器的卡片编排器：每个编排器只测量**自己的卡片网格容器宽度**，在
`紧凑 compact (<560px)`、`标准 standard (560–919px)`、`多列 multi (>=920px)`
三种布局间切换（1 / 2 / 3 轨道）。不使用任何视口全局断点（`@media`），
布局来源是 `ResizeObserver` 容器测量 + CSS `container-type` / `@container`。

## 需求落点

- 多层父容器测量链：`#card-scroll → #outer-container → #inner-container →
  #primary-orchestrator → [data-card-grid="primary"]`；侧栏还有一个独立的
  内层编排实例（6 张卡），在自己的窄容器里独立进入紧凑布局。
- 迟到字体（`document.fonts` + `loadingdone`）、迟到图片（`load/error`）、
  浏览器缩放（`ResizeObserver` + `visualViewport` + window resize）、
  用户密度（宽松/舒适/密集，只改 CSS 变量）后都会合并重测；图片槽位固定
  `16:9` 宽高比，卡片高度零跳变。
- 业务选择与键盘焦点一律按稳定身份 `data-card-id` 映射；布局切换不重建卡片
  节点，焦点自然保留；「按稳定 ID 恢复焦点」可显式重映射；网格支持
  `← → ↑ ↓ / Home / End / Enter / Space` 与 roving tabindex。
- 多列转紧凑前捕获「距滚动视口顶部最近的可见卡片」及其相对偏移，布局完成后
  按同一稳定 ID 恢复 `scrollTop` 并连续 3 帧沉降校正。
- 单调代际门 `GenerationGate`：迟到的尺寸/字体/图片回调与旧目标响应都不得
  覆盖当前尺寸与选择；快速切换目标时活动目标立即更新，旧目标 12 条记录以
  `snapshot-locked` 冻结缓存，只有最新代际写入当前编排器；每个目标各自
  记住自己的业务选择，切回锁定快照时恢复。
- Go 标准库请求处理器同源提供页面与模拟 API；响应中的 `selection` 恒为
  `null`，Go 不持有、不改写页面选择；`structure.regions` 与卡片 DOM 槽位
  （media / identity / metrics / tags / actions）一一对应。

## 目录结构

```
cmd/server/main.go            # 入口：-addr / -web-dir，路由与访问日志
internal/cards/
  model.go                    # 契约类型、布局阈值、页面结构
  seed_data.go                # 3 个目标 × 12 条稳定模拟记录（生成）
  store.go                    # 锁定快照、修订号、请求序号、图片 URL
  handlers.go                 # /api/* 处理器与 JSON 信封、延迟注入
  image.go                    # 确定性 16:9 SVG 卡片图生成
  handlers_test.go            # Go 契约测试
web/
  index.html                  # 页面结构与全部稳定钩子（id / data-* / ARIA）
  styles.css                  # 容器查询、三模式、密度变量、无 @media
  layout-core.js               # 纯逻辑内核：阈值、代际门、锚点、键盘步进
  record-store.js             # 目标记录仓库：锁定缓存 + 代际
  card-orchestrator.js        # CardOrchestrator：测量/布局/焦点/锚点
  app.js                      # 装配：目标切换、密度、实验按钮、状态面板
  embed.go / favicon.svg
test/
  layout-core.test.mjs        # node:test 纯内核测试（8 项）
  verify.mjs                  # Playwright 端到端 42 项检查
```

## 运行

```bash
go run ./cmd/server -addr 127.0.0.1:18041
# 打开 http://127.0.0.1:18041/
```

服务器用 `//go:embed` 内嵌 `web/`，单进程同源提供页面与 API；也可用
`-web-dir web` 从磁盘读取前端（开发热改）。默认仅监听 `127.0.0.1`。

## 测试

```bash
go test ./...                      # Go 契约与嵌入资源测试
node --test test/layout-core.test.mjs
npm run test:kernel

# 端到端（需要本机 Chrome + Playwright；脚本会自动探测
# /home/hj/.cache/ms-playwright 与 /home/hj/pwtest/node_modules/playwright）
BASE=http://127.0.0.1:18041 node test/verify.mjs
npm run test:e2e
```

`test/verify.mjs` 覆盖：无 `@media`、12+6 卡片、内层独立紧凑、960 外层经
多层内边距得到 892px 标准两列、1080 得 1012px 多列三轨、card-07 选择/焦点
身份、锚点偏移 24px 跨布局保持、密度切换、方向键步进、900ms 迟到图片高度
零变化、字体重测、快速切目标竞态隔离与 materials 锁定缓存、teams 默认首张、
切回 projects 恢复 card-07、视口变化保持选择、全程无未捕获异常。

## HTTP 契约

- `GET /api/health`
- `GET /api/container-cards/targets` → 3 个目标与布局策略（`selection: null`）
- `GET /api/container-cards?target=projects|materials|teams[&density=spacious|comfortable|dense][&delay_ms=N]`
  → 与页面结构对齐的 12 条卡片、`structure`、`layoutPolicy`、`recordLock`、
  `context`，且 `selection` 恒为 `null`
- `POST /api/container-cards/refresh` `{"target":"projects"}` → 修订号 +1
- `GET /api/card-image?target=&id=<target>-card-NN&width=640&height=360[&delay_ms=N]`
  → 确定性 SVG（固定比例槽位）

前端可通过 `window.cardOrchestrators.primary` / `window.cardRepository` /
`window.__orchestratorApp.selectTarget(id)` 检视或驱动状态。
