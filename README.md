# 伪本地化预览工具（Pseudo-Localization Preview）

对本地界面中文字符串生成不同膨胀比例的伪译文，内置**变量 / 链接 / 键盘快捷键
保护**、确定性稳定生成、极端长度截断定位，以及带响应版本的 Go 数据服务与
“导入旧数据仅进本地暂存、绝不冒充最终提交”的状态边界。纯本地运行，无外部服务。

## 运行

```bash
go run ./cmd/server                 # 默认 :8080；可用 -addr 127.0.0.1:19002 或 ADDR 覆盖
# 打开 http://127.0.0.1:8080/

go test ./...                       # Go 引擎黄金对等 + 存储 + HTTP 接口/冲突测试
npm test                            # Node 内置 test runner：JS 引擎/状态机/截断与比较（26 项）
node scripts/gen-golden.mjs         # 用 JS 引擎重新生成 testdata/cases.json 黄金夹具
bash scripts/smoke.sh               # 启动真实服务的 curl/jq 端到端冒烟（默认端口 19002）
```

前端为 `cmd/server/assets/` 下的原生 ES Module（无构建步骤、无 npm 依赖），
由 Go 服务 `go:embed` 打包，单个二进制即可托管页面与 API。

## 目录结构

```
cmd/server/main.go                 入口：embed 前端、注册路由、版本中间件
internal/pseudo/                  伪本地化引擎（Go 版，与 JS 逐字节对等）
  token.go                         受保护片段扫描：变量/占位符、链接、快捷键
  generate.go                      FNV-1a 种子、mulberry32、按比例定长填充、Render
  pseudo_test.go                   黄金夹具对等 + 稳定性/不重不丢/分类/极端长度
internal/store/                    版本化目录与最终提交历史（内存，保留全部修订）
  seed.go                          34 条中文界面种子字符串
  store.go                         乐观并发 baseVersion、409 冲突、修订历史
internal/api/server.go             统一版本信封、版本头、全部 HTTP 接口与测试
internal/api/server_test.go        信封/版本头/目录/预览/提交冲突/静态资源
cmd/server/assets/
  index.html                       三栏工作台 + 模拟应用窗口（工具栏/菜单/侧栏/标签/对话框/状态栏）
  styles.css                       布局、受保护片段配色、截断标记、定位动画、响应式
  js/tokens.js                     与 Go 同构的保护片段分词器
  js/engine.js                     确定性伪译文引擎（哈希/PRNG/定长膨胀/分段）
  js/seed.js                       种子目录的离线兜底镜像
  js/icons.js                      无字体依赖的内联 SVG 图标
  js/state.js                      预览状态机、旧数据导入迁移、重放、提交标记、导出
  js/storage.js                    localStorage 持久化与损坏隔离
  js/client.js                     带 ApiError 的版本化 API 客户端
  js/truncation.js                 截断度量分类与审计视图模型（纯函数）
  js/compare.js                    提交版本 diff 与客户端/服务端引擎比对
  js/render.js  js/layout.js  js/panels.js  js/app.js   DOM 渲染、布局测量、面板与接线
testdata/cases.json                Go/JS 共用的 21 条黄金用例（含期望伪译文与指纹）
testdata/engine.node.test.js       浏览器引擎测试（9 项）
testdata/state.node.test.js        暂存/导入/重放/提交边界与持久化测试（10 项）
testdata/truncation.node.test.js   截断分类、审计排序、版本 diff、引擎比对（7 项）
scripts/smoke.sh                   真实 HTTP 服务冒烟
```

## 核心行为与需求对照

- **不同长度的伪译文**：比例档位 `1.0 / 1.25 / 1.5 / 2.0 / 3.0 / 4.0 / 8.0`
  （另有滑块 1–8 步进 0.25）。每个纯文本段按 `ceil(字数 × 比例)` 精确达到目标
  长度，保留全部原文字符并按确定性 PRNG 插入常用 CJK 填充字；比例越大文本越长，
  布局压力可逐级检查。
- **保护变量、链接、键盘快捷键**：扫描器把字符串切成有序片段，受保护片段
  （`{name}`、`{{count}}`、嵌套 ICU、`%s`/`%1$d`/`%.2f`/`%%`、`${x}`；
  `<a href>…</a>`、`[标签](url)`、`http(s)://`、`www.`；`Ctrl+S`、
  `Ctrl/Cmd+S`、`Ctrl+Shift+P`、`Ctrl+,`、`⌘C`、`⌘⇧P`、`F5`、`Esc`、`Delete`
  等）原样输出、位置不变。目录卡片中变量/链接/快捷键以三色芯片展示，链接芯片
  渲染为经 `http(s)/mailto` 白名单过滤的真实可点锚点。
- **稳定结果**：生成种子 = `FNV-1a32("pseudoloc-v1:" + 原文 UTF-8 字节)`，
  PRNG 为 mulberry32；同一中文原文无论重复预览、刷新、导入重放还是在 Go/JS
  两端生成，伪译文与 8 位指纹完全一致。`testdata/cases.json` 的 21 条黄金输出
  同时被 `go test` 与 `node --test` 校验，证明两端逐字节对等。
- **占位符不重复、不丢失**：渲染只在文本段插入填充，受保护片段每段恰好出现
  一次；测试断言每个受保护值在输出中的出现次数与原文相同，且按原顺序构成
  子序列。切换比例只重写标签文本与重新测量，受保护序列在所有比例下保持不变。
- **切换比例只重排显示**：比例是纯视图设置；控制器不重建控件树、不改写原文与
  暂存数据，仅更新 `[data-pl-label]` 文本、`body[data-ratio]` 并触发重新审计。
- **清理恢复原文与原布局**：“清理伪本地化”关闭模式，所有标签回到原始中文
  （E2E 断言 `保存（Ctrl+S）` 逐字恢复），`body[data-pseudo=off]` 隐藏伪译区，
  截断审计按原始布局重新测量。
- **极端长度仍能定位被截断控件**：布局模拟真实工具栏/菜单/侧栏/标签/表单/
  对话框/状态栏，单行省略号用 `scrollWidth>clientWidth`、多行 clamp 用
  `scrollHeight>clientHeight` 判定；审计面板按溢出像素排序列出全部被截断控件，
  每项“定位”通过稳定 `data-control-id` 在任意嵌套滚动容器中
  `scrollIntoView` 并播放蓝色高亮动画；顶部计数与“只看截断”过滤联动。
- **Go 数据服务标明响应版本，供页面比较**：所有 `/api/*` 响应使用统一信封
  `{ok,service,version,apiVersion,engineVersion,dataVersion,requestId,data,error}`，
  并带响应头 `X-PseudoLoc-Service/Version/API/Data-Version`；`GET /api/version`
  返回服务版本、引擎版本与当前数据版本。页面“响应版本与页面比较”面板展示版本
  元信息、提交历史、任意两个修订的增/删/改 diff，以及“客户端 JS 引擎 vs
  Go 服务端引擎”的 34 条逐字比对（E2E 实测 34/34 一致）。
- **导入/重放旧数据不得冒充最终提交**：导入器兼容本工具导出信封与 v0/v1 旧
  结构（`strings/items/entries/records/data`、裸字符串数组、单条对象），解析、
  迁移与校验在浏览器本地完成；无论旧数据是否自带 `committed:true`、
  `status:"committed"` 或 `version:N` 声明，导入后一律成为
  `stage:"staging", committed:false` 的本地暂存记录，旧声明仅保留为
  `claimedCommitVersion` 提示并在报告中计数降级。重放只重算预览与计数。
  只有用户点击“提交暂存到数据服务”才 `POST /api/commits`（携带
  `baseDataVersion` 乐观锁），成功后服务端追加不可变修订并返回新
  `dataVersion`，本地记录才标记 `已提交 vN`；过期基准返回 `409
  version_conflict` 与当前版本，前端刷新版本后重试。导入全程不调用提交接口，
  E2E 断言导入后 `GET /api/commits` 仍为 0 个版本。
- **失败不画成功**：API 错误返回显式 `{ok:false,error:{code,message,details}}`
  与正确 HTTP 状态；客户端抛 `ApiError`，页面以 toast/横幅展示，服务不可用时
  回退内置种子并明确提示版本比较/提交不可用。

## HTTP 接口

所有接口返回统一版本信封；响应头同时携带 `X-PseudoLoc-Version` 与
`X-PseudoLoc-Data-Version`。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查与版本标记 |
| `GET` | `/api/version` | 服务/API/引擎/算法版本、当前 `dataVersion`、可选比例档位 |
| `GET` | `/api/catalog` | 34 条内置中文界面字符串（含保护片段样例） |
| `POST` | `/api/pseudo/preview` | 服务端伪译文：`{ratio, source}` 或 `{ratio, items:[{id,source,ratio?}]}`，返回逐字结果、指纹、token、长度 |
| `GET` | `/api/commits` | 最终提交修订列表（最新在前，不含记录体） |
| `GET` | `/api/commits/{version}` | 取指定修订完整快照（含记录），未知版本 `404` |
| `POST` | `/api/commits` | 显式提交：`{baseDataVersion,note,ratio,pseudoEnabled,records}`；基准过期 `409 version_conflict`（details 含 currentDataVersion），空记录 `400` |
| `GET /` | 静态资源 | `go:embed` 托管 `index.html` 与 `assets/`（JS/CSS） |

## 测试与验证

- `go test ./...`：黄金夹具 21 例 Go/JS 逐字节对等、重复稳定、比例单调与
  精确长度、保护片段计数/顺序不变、比例切换保护序列不变、分类边界、极端
  长度；存储版本化与冲突；HTTP 信封/版本头/预览黄金值/提交与 409/404/400/
  静态资源。
- `npm test`：26 个 Node 原生测试，覆盖 JS 引擎黄金对等与全部不变量、
  旧数据导入迁移与“声明降级为暂存”、重放确定性、显式提交标记、导出往返、
  localStorage 损坏隔离、截断分类/审计排序、版本 diff、双引擎比对。
- `bash scripts/smoke.sh`：构建并启动真实服务，校验版本头、目录数量、
  预览黄金字符串、提交 v1、过期基准 409、提交 v2 与历史、404/400、静态托管。
- 另有 headless Chromium + Playwright 端到端核验（开发期执行）：34 卡片
  渲染、1.5×→8× 长度增长且保护片段不丢、截断计数 18→29、定位闪烁且控件
  进入视口、清理逐字恢复原文、稳定性自检 238 次一致、导入旧数据后服务端
  0 提交、显式提交 v1/v2、客户端/服务端 34/34 一致、版本 diff 正确、
  浏览器控制台零错误。

## 设计说明

- 伪译文采用“保留全部原文字符 + 确定性插入填充字”的膨胀策略：对中文界面
  布局检查而言，长度随比例精确可控，且原文始终是伪译文的子序列，便于人工
  对照与“清理恢复”。
- 随机性完全来自原文内容哈希，没有运行时随机种子或时间参与生成；因此
  同一原文在任何时间、任何机器、Go 或 JS 中都得到同一结果。
- 本地暂存（localStorage）与服务端最终提交（内存版本库）是两条严格分离的
  数据通道：导入/重放永远不写服务端，提交必须携带正确 `baseDataVersion`，
  服务端保留全部历史修订供页面比较。
