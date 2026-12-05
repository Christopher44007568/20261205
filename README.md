# 字体回退检查器（Font Fallback Checker）

本地 Go 数据服务 + 原生 ES Module 页面，用于加载本地字体清单和多语言测试字符串，并列展示：

- 每种语言的有效字体候选链、每个字符实际由哪个字体的 cmap 字形承接；
- 基于字体二进制表的可观测缺字证据，而不是根据字体名称或声明脚本猜测覆盖；
- 替换首选字体后的 Go `hmtx` 宽度/换行投影与浏览器 DOM 实测布局差异；
- 版本化结构化载荷、原子落盘回读，以及迟到/旧世代结果的隔离台账。

## 快速运行

```bash
go run .
# 打开 http://localhost:18009
```

默认从仓库根目录读取 `data/font-manifest.json` 与 `data/test-strings.json`，并优先托管 `web/`；若 `web/` 不存在，则使用 `go:embed` 打包的前端。默认运行记录写入 `var/font-fallback-runs/`。

可通过参数或环境变量覆盖：

```bash
go run . -addr :18009 -data-dir data -web-dir web -run-dir var/font-fallback-runs
# 等价环境变量：ADDR、DATA_DIR、WEB_DIR、RUN_DIR、ARTIFACT_DIR
```

## 验证

```bash
go test ./...          # SFNT cmap、分析引擎、原子存储、版本化 API 测试
npm test               # Node 原生测试：世代守卫、落盘闸门、视图渲染（11 项）
bash scripts/smoke.sh  # 构建并启动临时服务，校验 API、落盘、局部重算和静态资源
```

可选真实 Chromium E2E（本机已有 Playwright 缓存时）：

```bash
# 先在另一个终端启动：go run . -addr :18010
PLAYWRIGHT_CORE_PATH=/path/to/playwright-core \
BASE_URL=http://127.0.0.1:18010 \
node scripts/e2e-check.cjs
```

E2E 覆盖 9 张语言卡、初始全量 + 英文替换 + 中文文本编辑/替换 + 迟到演练共 5 次分析请求、文本保持、单语言请求范围、横向溢出和迟到台账。

## 数据文件

- `data/font-manifest.json`：本地字体条目。`declaredScripts` 只是清单登记的元数据，不能作为覆盖结论。
- `data/test-strings.json`：语言、标签、测试字符串和默认候选 ID 顺序。
- `data/fonts/`：随项目提供的真实 TTF/OTF 字体；检查器直接解析这些文件。
- `missing-demo` 是故意保留的不可读字体条目（`data/fonts/not-present-font.ttf`），用于验证加载失败时保留原字体名称、路径和测试字符串上下文。

新增字体时，把字体文件放入 `data/fonts/`，在清单中增加 `id/name/family/file/format`，再把 `id` 加入某个语言的 `candidateIds` 或在界面下拉框中选择即可。

## 覆盖证据口径

`internal/fontscan` 使用 Go 标准库读取 SFNT/OpenType 表，不依赖字体名称：

- 解析表目录、`cmap` 格式 0/4/6/12、`head.unitsPerEm`、`hhea`、`hmtx`、`maxp`、`name`；
- 每条字符检查记录平台 ID、编码 ID、cmap 格式、子表偏移、glyph ID 和可读详情；
- 同时计算字体 SHA-256、内部家族名、UPM 和每个 glyph 的 advance em/px。

逐字符状态严格区分为：

- `covered`：首选链位置的候选给出非 0 且不超出 `maxp` 的 glyph；
- `fallback`：首选候选没有有效映射，但链上后续可读字体给出 cmap 证据；
- `missing`：链中所有字体均成功解析，且 cmap 明确没有有效字形映射；
- `unverified`：候选链包含无法读取或解析的字体，且没有已验证承接结果；此时只报告“无法确认”，不猜测该字体覆盖。

界面中“字体候选”和“实际缺字证据”是两个独立区域：前者展示链顺序、清单声明、加载状态、内部字体元数据和实际承接字符数；后者展示码位、出现位置、每个候选的 cmap/glyph 证据、已确认缺字分组和无法确认分组。完整逐字符记录也在落盘 JSON 的 `glyphs` 字段中。

## 布局变化

服务端使用 `hmtx` advance 按字号计算每个字符宽度，并按固定测量容器做贪心换行；`baselineLayout` 对清单默认链计算，`currentLayout` 对用户替换后的有效链计算，`layoutDiff` 给出总宽度、百分比、行数和高度差。

前端还会通过 `/api/v1/fonts/{id}/file` 加载 `FontFace`，在同一测试字符串的基线/替换两个样例上执行浏览器 DOM 测量，显示实际宽高、行数和字号。文本始终保存在 `textarea` 状态和样例文本节点中；结果区域更新不会重建输入框，因此切换字体不会让输入文本消失。

## 局部重算

- 首次加载使用一个全语言请求；
- 替换某语言的首选字体时，前端只发送 `languageIds: ["<language-id>"]` 和该语言的 `assignments`；
- 编辑某语言文本后点击“重算该语言”也只发送该语言的 `textOverrides`；
- 客户端只更新对应语言卡片的候选、证据和布局区域，其他语言的已验证结果保持不变。

## 版本化 Go 数据服务

所有响应使用统一信封，并携带版本头，便于定位前后端或载荷差异：

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| `GET` | `/api/v1/health` | 健康检查与服务/清单版本 |
| `GET` | `/api/v1/version` | 支持的请求/响应版本和端点 |
| `GET` | `/api/v1/manifest` | 本地字体清单与测试字符串 |
| `POST` | `/api/v1/fallback/analyze` | 按请求版本返回结构化字体回退载荷 |
| `GET` | `/api/v1/runs/{runId}` | 回读真实落盘的完整运行记录 |
| `GET` | `/api/v1/fonts/{fontId}/file` | 提供清单内字体文件给浏览器 `FontFace` |

请求版本为 `font-fallback-request/1`，响应版本为 `font-fallback-response/1`。响应数据包含 `manifestVersion`、`stringsVersion`、`selectionVersion`、`requestVersion`、`responseVersion`、`runId` 和每语言结果；响应头包含 `X-Fallback-Service`、`X-API-Version`、`X-Response-Version`、`X-Request-Id`、`X-Run-Id`、`X-Persistence`。

示例：

```bash
curl -sS http://127.0.0.1:18009/api/v1/manifest | jq '.data.manifest.manifestVersion'

curl -sS -X POST http://127.0.0.1:18009/api/v1/fallback/analyze \
  -H 'Content-Type: application/json' \
  -d '{"requestVersion":"font-fallback-request/1","languageIds":["en"],"assignments":{"en":"dejavu-mono"}}' \
  | jq '.data.languages[0].layoutDiff, .persistence'
```

## 落盘与迟到结果

每次分析在返回 HTTP 响应前完成：

1. 生成服务端 `runId`；
2. 将请求、结构化结果和证明写入同目录临时文件；
3. `Sync` 文件并原子 `rename` 为 `var/font-fallback-runs/{runId}.json`；
4. 重新读取文件并校验内容/记录证明；
5. 响应中的 `persistence` 包含 `persisted=true`、`readBack=true`、`runId`、`artifact`、`bytes`、`sha256`。

前端不会只凭 HTTP 200 显示完成：它还会调用 `GET /api/v1/runs/{runId}` 回读记录，确认 `runId` 和持久化证明一致后才更新当前语言卡片与顶部完成状态。

客户端为每个语言作用域维护世代号。快速连续切换时，旧请求即使晚返回，也会先经过同样的落盘回读；若它不属于当前世代，只进入“迟到结果台账”，显示运行 ID、哈希、请求 ID 和落盘 JSON 链接，不会覆盖当前卡片。工具栏“演练迟到结果”会对阿拉伯语发出一个延迟 1.8 秒的旧世代探针，并立即发起当前重算，可直接观察该行为。

清单接口初次成功后会缓存到 `localStorage`；若服务端清单暂时不可达，页面可显示上次缓存的字体名称和测试字符串上下文。字体条目或字体文件加载失败时，后端保留原始 `name/path/error`，界面不删除该条目，也不把名称相似当作覆盖。

## 目录结构

```text
main.go                         Go 入口、参数/环境变量、内嵌或磁盘静态前端
data/font-manifest.json         本地字体清单
data/test-strings.json          多语言测试字符串与默认候选链
data/fonts/                     真实字体文件
internal/fontscan/              SFNT cmap/hmtx/name 解析与逐码位证据
internal/manifest/              清单和测试字符串加载、校验、路径解析
internal/fallback/              候选链、逐字符判定、风险汇总、布局投影、版本指纹
internal/store/                 运行记录原子落盘与回读
internal/api/                   版本化 HTTP API、静态字体路由、测试
web/index.html                  页面骨架
web/styles.css                  响应式样式
web/js/core.js                  版本常量、世代守卫、落盘闸门、纯函数
web/js/api.js                   版本化 fetch 客户端
web/js/app-state.js             共享状态、通知、摘要、持久化确认
web/js/actions.js               初始/局部重算、迟到演练
web/js/card-result.js           只更新卡片结果区域
web/js/candidate-view.js        字体候选与实际承接
web/js/evidence-view.js         缺字/无法确认证据和逐字符记录
web/js/layout-view.js           布局差异与双样例
web/js/browser-layout.js        FontFace 加载与 DOM 测量
web/js/*.test.js                Node 原生测试
scripts/smoke.sh                端到端 HTTP 冒烟
scripts/e2e-check.cjs           可选 Playwright/Chromium 交互检查
```

## 当前本地样例的实测结论

在本仓库随附字体和当前容器中，自动化验证观察到：

- 英语默认由 `DejaVu Sans` 覆盖；替换为 `DejaVu Sans Mono` 后，18px 总 advance 从 `807.52px` 增至 `921.14px`（+14.07%）。
- 简体/繁体中文主要由 `Noto Sans SC` 的 cmap 字形承接；日语由 `Droid Sans Fallback` 承接假名和汉字。
- 韩语 `U+AE00`（글）等码位在随附 DejaVu、Droid、Noto Sans SC 的 cmap 中均无有效映射，界面会给出逐条候选证据；这表示当前本地清单的缺字风险，而不是解析器按名称推断。
- 天城文测试串在当前随附字体中同样存在已确认缺字；`load-failure` 语言仅引用缺失夹具，全部字符标记为 `coverage_unverified`。
- `go test ./...`、`npm test`、`bash scripts/smoke.sh` 和 Playwright E2E 均通过。

若安装或加入覆盖韩语/天城文的本地字体并更新清单，重新计算后这些分组应基于新的 cmap 证据消失或转为后续候选承接；界面不需要修改代码。
