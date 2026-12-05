# CSS Grid 区域编辑器（Grid Area Editor）

一个零前端构建依赖的可视化 CSS Grid 区域编辑器：拖拽调整**列宽、行高与区域跨度**，
代码面板实时生成 `grid-template-columns / grid-template-rows / gap` 与每个区域的
`grid-column / grid-row`（以及合法时的 `grid-template-areas` 命名图）。内置**实际冲突检测、
可应用的安全回退配置、草稿/正式布局分离、撤销恢复尺寸与选择、能力不支持时的静态方案**，
并由 Go 标准库请求代理提供「Grid 区域流程」轮次数据与**带元数据的失败响应**。

## 需求落点（验收对照）

- **三种拖拽**：列标尺手柄调列宽、行标尺手柄调行高（指针 + 键盘方向键，`Shift` 大步进，
  手柄为 `role="slider"` 并带 `aria-valuenow/min/max`）；区域右/下边缘手柄按网格线吸附
  调整 `colEnd / rowEnd`，并显示红色吸附线。
- **CSS 与预览同源**：`web/layout-core.js` 的 `generateCSS()` 是唯一序列化器；生成的文本
  既写入代码面板（`#css-code`），又原样注入 `<style id="generated-css-style">` 驱动画布，
  E2E 断言两者文本严格相等且画布计算值与 CSS 一致。
- **拖动预览不覆盖正式布局**：拖拽中的几何变化只存在于 `editor.drag.preview`，正式
  `editor.layout` 与「正式布局」状态不变；松手且校验通过才作为**一次调整**提交入历史；
  若产生冲突则进入 `pendingDraft`，显示待处理条，正式布局保持不变，可「放弃预览」或
  「应用回退配置」。
- **实际冲突 + 回退配置**：`analyzeLayout()` 报告
  `AREA_OVERLAP`（区域对 + 具体重叠单元格 `C{r}R{c}`）、`SPAN_OUT_OF_BOUNDS`、
  `TRACK_MIN_SIZE`（实际/最小/缺口 px）、`AREA_MIN_SIZE`（区域跨度实际值 vs 内容要求）。
  冲突面板逐条展示中文信息与结构化明细；`buildFallback()` 对重叠/越界生成
  **单列堆叠安全回退**（每区独占一行、满足最小尺寸，CSS 用 `minmax()`），对仅最小尺寸
  不足生成**夹紧/补宽回退**（保留原排布）；回退 CSS、回退预览与「应用回退配置」按钮齐备，
  应用后仍可撤销。
- **撤销一次调整恢复行列尺寸和选择**：每次提交保存快照
  `{ layout, selectedAreaId, selectedTrackId, label }`；`Undo`（按钮 / `Ctrl/Cmd+Z`，
  `Ctrl+Shift+Z` 重做）同时恢复轨道尺寸与区域选择；无效待处理预览下撤销等价于放弃预览。
- **能力不支持 → 清晰静态方案**：`detectCapability()` 用 `CSS.supports('display:grid')`
  与 `grid-template-areas` 探测；顶栏「能力模拟」可强制进入不支持模式（验收用）。静态方案
  是语义化**区域卡片 + 轨道配置表 + 可复制的完整 CSS**，是可读、可打印、可直接使用的布局，
  而非不可用的示意图。
- **Grid 区域恢复可见后先暂存选择**：「隐藏 Grid 区域」只隐藏画布并显示占位；
  「恢复 Grid 区域」时立即 `stashSelection()`，且每次「加载新一轮数据」在发起 Go 请求前
  再次暂存（原因 `region-restored` / `after-restore-before-round` / `before-round`），
  暂存写入面板与 `sessionStorage`，流程日志严格按 `暂存 → 代理请求 → 数据进入` 排序；
  新轮次按稳定区域 ID 恢复选择，ID 不存在时回退到首个区域并记录。
- **Go 请求代理的失败响应保留元数据**：前端只调用同源 Go 代理 `/api/grid-flow/*`；
  代理向后端种子数据源取轮次，支持按请求 `?fail=<mode>` 或 `POST /api/grid-flow/failure`
  开关注入 `proxy-500 / bad-gateway(502) / unavailable(503) / timeout(504) / conflict(409)`。
  失败信封含 `status:"error"`、稳定 `error.code`、中文 `message`、`retryable` 与
  `meta + error.details`（`flowId=grid-region-flow`、`requestId`、`round`、`mode`、
  `generatedAt`、`upstream` 等），响应头回带 `X-Grid-Flow-Request-Id`。前端以
  `FlowRequestError` 渲染错误码与元数据、保留当前正式布局/选择，并提供「重试本轮」。

## 目录结构

```
cmd/server/main.go              # 入口：-addr / -web-dir，PORT/GRID_EDITOR_ADDR 环境变量，访问日志
web/
  index.html                    # 页面结构与全部稳定钩子（id / data-* / ARIA）
  styles.css                    # 编辑器 chrome、标尺、手柄、区域、冲突/回退、流程面板、静态方案
  layout-core.js                # 纯逻辑内核：模型、CSS 序列化、冲突分析、回退、能力探测、暂存
  grid-editor.js                # GridEditor 控制器：渲染、指针/键盘拖拽、吸附、历史、选择
  flow-client.js                # Go 代理客户端：轮次/状态/故障开关，FlowRequestError 元数据
  app.js                        # 装配：流程编排、暂存顺序、日志、可见性、静态方案
  embed.go / favicon.svg        # 资源 embed（单二进制即可提供全站）
internal/gridflow/
  model.go                      # 契约类型、信封/Meta/FailureBody、故障模式映射
  seed.go                       # 3 个确定性轮次（第 1 轮与前端默认五区完全一致）
  proxy.go                      # 请求代理：requestId、上游抽象、延迟、故障注入与元数据
  handlers.go                   # /api/grid-flow/* 及 /api/grid-area-flow|grid-region-flow|grid/flow 别名
  handlers_test.go              # Go 契约测试（成功/五类失败/开关/别名/上游错误/轮次循环）
test/
  layout-core.test.mjs          # node:test 内核测试（10 项）
  editor-normalize.test.mjs     # fr→px 归一化回归（2 项）
  verify.mjs                    # Playwright 端到端 120 项检查（API + 浏览器全流程）
package.json / go.mod           # 仅 Go 标准库；前端零依赖
```

## 运行

```bash
# 方式一：Go 直接运行（默认监听 127.0.0.1:18042，内嵌前端）
go run ./cmd/server -addr 127.0.0.1:18042
# 或 npm 脚本
npm run serve
# 打开 http://127.0.0.1:18042/

# 开发时可用磁盘前端目录（改 web/ 即时生效）
go run ./cmd/server -addr 127.0.0.1:18042 -web-dir ./web
```

端口优先级：`-addr` flag > `GRID_EDITOR_ADDR` / `ADDR` > `PORT`（拼成 `127.0.0.1:$PORT`）> 默认 `127.0.0.1:18042`。

## 测试

```bash
npm run test:go       # go test ./...（代理契约）
npm run test:kernel   # node --test test/*.test.mjs（12 项纯内核）
npm run build         # go build ./...

# 端到端（先启动服务；Playwright 自动从 /home/hj/pwtest 或 node_modules 解析）
BASE=http://127.0.0.1:18042 node test/verify.mjs
```

`test/verify.mjs` 覆盖：Go API 全部失败模式与元数据/别名；初始 CSS↔画布计算值一致；
列/行拖拽的草稿隔离、提交、撤销同时恢复尺寸与选择；重叠冲突明细与堆叠回退应用/撤销链；
最小尺寸缺口与夹紧回退；跨度拖拽待处理、放弃与待处理回退；强制不支持 Grid 的静态方案；
隐藏/恢复→暂存→三轮数据（含 fr 轮次归一化与选择回退）；UI 失败响应元数据、布局不被覆盖、
重试与清除；以及无未捕获 pageerror。

## API 契约（同源）

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/grid-flow/health` | 健康检查与当前故障模式 |
| `GET /api/grid-flow/state` | 流程状态、故障开关、请求计数、轮次清单 |
| `GET /api/grid-flow/round?round=N&fail=MODE&delay_ms=MS` | 代理取第 N 轮（循环）；`fail` 单次注入 |
| `GET /api/grid-flow/rounds` | 全部种子轮次 |
| `POST /api/grid-flow/failure` `{"mode":"none\|proxy-500\|bad-gateway\|unavailable\|timeout\|conflict"}` | 服务端故障开关 |
| 别名 `/api/grid-area-flow/*`、`/api/grid-region-flow/*`、`/api/grid/flow/*`、`/api/grid/round`、`/api/grid/state` | 同一契约 |

成功信封：`{ "status":"ok", "schema":"grid-area-flow/v1", "meta":{flowId,requestId,round,upstream,generatedAt}, "round":{round,id,title,layout} }`。
失败信封（HTTP 409/500/502/503/504）：

```json
{
  "status": "error",
  "schema": "grid-area-flow/v1",
  "meta": { "flowId": "grid-region-flow", "requestId": "req-000002-f5be80", "round": 2, "mode": "bad-gateway", "retryable": true, "generatedAt": "..." },
  "error": {
    "code": "GRID_FLOW_UPSTREAM_BAD_GATEWAY",
    "message": "Grid 区域流程上游数据源返回了无效响应（502 Bad Gateway）。",
    "retryable": true,
    "details": { "requestId": "req-000002-f5be80", "mode": "bad-gateway", "round": 2, "injectedBy": "query-override" }
  }
}
```

## 关键稳定钩子

- 画布/标尺：`#grid-canvas`、`#col-ruler`、`#row-ruler`、`[data-track-id]` 标尺手柄、
  `.grid-area[data-area-id]`、`.area-span-handle[data-span-axis|data-area-id]`、`.snap-line`。
- 输出/状态：`#css-code`、`#generated-css-style`、`#layout-state-chip`、`#undo-btn`、`#redo-btn`、`#reset-btn`。
- 冲突/回退：`#conflict-count`、`#conflict-list li[data-conflict-code]`、`#fallback-css`、
  `#fallback-grid`、`#apply-fallback-btn`、`#pending-bar`、`#cancel-draft-btn`、`#pending-apply-fallback-btn`、
  `#demo-overlap-btn`、`#demo-min-size-btn`。
- 静态方案：`#static-fallback`、`#static-regions .static-region-card[data-area-id]`、`#static-tracks`、`#static-css`、`#capability-mode`。
- Grid 区域流程：`#toggle-grid-visibility-btn`、`#restore-grid-btn`、`#grid-hidden-placeholder`、
  `#load-round-btn`、`#flow-round-label`、`#fail-mode`、`#set-failure-btn`、`#clear-failure-btn`、
  `#flow-error`、`#flow-error-code/message/meta`、`#retry-round-btn`、`#flow-meta`、
  `#selection-stash[data-has-stash]`、`#stash-area-name/id/meta/time`、`#flow-log`。
- 调试句柄：浏览器控制台可访问 `window.gridAreaEditor`（状态/历史/快照）与 `window.gridFlowClient`。

## 设计约定

- 区域跨度使用与 CSS 一致的 **1 基网格线号**（`colStart/colEnd` 为 `grid-column: start / end`）。
- 编辑态轨道以 `px` 为主以保证标尺与画布像素对齐；Go 轮次中的 `fr` 轨道在载入时按 920px
  设计宽度归一化为 px（保留 `min` 下限）；安全回退的堆叠布局则使用 `minmax(minPx, 1fr)`。
- 所有冲突判定与回退都是纯函数，Node 与浏览器共用 `layout-core.js`，可离线测试。
