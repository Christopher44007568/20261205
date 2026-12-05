# 密度工作台 · Density Console

可切换 **宽松 / 标准 / 紧凑** 三档密度的后台工单工作界面，配套 Go 编写的本地「界面密度调节器」服务：
行高、间距、图标、文字随档位联动，所有可点击控件保持 ≥ 44px 无障碍命中区域；切换密度后选择、展开项与滚动锚点保持；
用户自定义尺寸与预设档位**分开记录**、重置只清除对应来源；后台异步插入内容时滚动锚点不跳离当前项；
调节器对并发修改串行化，依赖缺失的调节转入**可恢复队列并保留待定**，支持本地重试；
恢复过程中若存在**较新且未处理**的修改，不会直接恢复旧版（返回 409 与拦截清单）。

## 运行

```bash
go run .                       # 默认监听 http://127.0.0.1:18047/
# 可选：-addr 127.0.0.1:PORT  -data-dir ./data   （DENSITY_ADDR / DENSITY_DATA_DIR 环境变量等效）
```

一键验证（gofmt + vet + go test + 构建 + 起服务 + Playwright 冒烟 58 项断言）：

```bash
bash scripts/verify.sh
# 仅浏览器冒烟（服务已在 18047 运行时）：
NODE_PATH=/home/hj/pwtest/node_modules node scripts/smoke.cjs http://127.0.0.1:18047
```

测试：`go test ./... -count=1`（并发与恢复核心另有 `-race` 覆盖）。

## 界面功能

- **三档预设**（`web/app.js` 与 `internal/density/model.go` 同一套令牌约定）：

  | 档位 | data-preset | 行高 rowHeight | 间距 spacing | 图标 iconSize | 文字 fontSize | 命中区域 |
  |---|---|---:|---:|---:|---:|---:|
  | 宽松 | `relaxed` | 56 | 16 | 20 | 15 | 44 |
  | 标准 | `standard` | 48 | 12 | 18 | 14 | 44 |
  | 紧凑 | `compact` | 40 | 8 | 16 | 13 | 44 |

- **无障碍点击区域**：密度只收缩视觉令牌；`.hit` 控件的边框盒恒为 44×44，紧凑行用负纵向外边距把布局足迹压到 `--row-h`，
  因此 Playwright 对 230+ 个可见交互元素的尺寸审计全部 ≥ 44px；焦点样式、`aria-pressed/checked/expanded`、键盘操作与 `prefers-reduced-motion` 齐备。
- **状态保持**：密度切换只改 CSS 变量与 `data-density`，不重建列表 DOM；`selected` / `expanded` 为独立状态集合并写入
  `localStorage["density-console:view:v1"]`。滚动采用**锚点补偿**：切换/插入前记录最靠上的完整可见行 id 与其视口偏移，
  布局变化后按同一偏移回补 `scrollTop`（同步 + 双 rAF 校正）。
- **自定义与预设区分**：拖动四个滑块进入 `custom` 档，紫色 `#custom-badge` 徽标、`.custom-panel[data-active=true]` 与
  `data-density="custom"` 形成独立视觉；自定义存 `localStorage["density-console:custom:v1"]`，预设存
  `localStorage["density-console:preset:v1"]`，服务端 `State.custom` 与 `State.Preset` 也是两条独立记录。
- **按来源重置**：`#reset-preset` 只把预设来源恢复为标准（自定义记录保留）；`#reset-custom` 只删除自定义来源并回退到上次预设（预设记录保留）。
- **后台异步插入**：`#insert-btn` 调 `POST /api/items/insert` 顶部插入工单；`#feed-toggle` 每 2.5s 自动插入；
  插入前后做锚点补偿，冒烟断言锚点行偏移误差 ≤ 4px。
- **调节器抽屉**（顶栏「调节器队列」）：展示依赖开关（`preset-catalog` / `custom-store` / `density-config`）、
  队列条目（状态徽章 `data-status`、缺失依赖、尝试次数、`[data-retry-id]` 重试）、全部排空与「恢复检查」报告。
- 调试钩子：浏览器控制台 `window.__DC.getState()` 返回 `{mode,tokens,selected,expanded,scrollTop,anchor,queue,deps,items,feed}`，
  另有 `__DC.captureAnchor()` / `insertRows()` / `selectPreset()` / `refreshQueue()`。

## HTTP 契约（Go 本地服务）

所有响应为 JSON；密度变更的约定字段包括 `ok / status / queued / retryable / change / changeId / queueId / revision / state / message / serverTime`，
队列条目同时提供 `status="pending"` 与 `queueState="queued"` 两种词汇便于本地重试脚本匹配。

| 方法与路径 | 说明 |
|---|---|
| `GET /api/density/state` | 当前密度状态、三档目录、自定义记录、依赖、队列与统计 |
| `POST /api/density/changes` | 提交密度调节（`kind=preset/custom/reset/apply`，可带 `preset`/`tokens`/`requires`/`baseRevision`/`clientId`） |
| `POST /api/density/reset` | `{"source":"preset"|"custom"}`，只清除对应来源 |
| `GET /api/density/queue` | 可恢复队列（待定条目） |
| `POST /api/density/queue/{id}/retry` | 本地重试单条；依赖仍缺失时返回 202 且保持 pending |
| `POST /api/density/queue/drain` | 按 Seq 顺序排空队列，返回 `applied` / `pending` |
| `GET/POST /api/density/dependencies` | 读取或设置依赖就绪状态（`{"name":"custom-store","ready":false}` 或 `{"dependencies":{...}}`） |
| `POST /api/density/recover` | 恢复队列；可带 `{"restoreRevision":N,"drainFirst":true}` |
| `GET /api/density/changes` | 完整修改审计日志（Seq / Revision / 状态） |
| `GET /api/items` · `POST /api/items/insert` | 52 条种子工单（含展开子任务）与异步插入 |

状态码约定：生效 `200`；依赖缺失入队 `202`（`status:"pending"`、`retryable:true`、`missingDeps:[...]`）；
版本冲突 `409`（`code:"revision_conflict"`，带 `baseRevision/currentRevision`）；
恢复被较新未处理修改拦截 `409`（`code:"newer_changes_unprocessed"`，带 `blockedBy / newestUnprocessedSeq`）；
非法尺寸 `400`（`code:"invalid_custom_size"`）。

示例：

```bash
curl -s localhost:18047/api/density/changes -H 'Content-Type: application/json' \
  -d '{"kind":"preset","preset":"compact"}'

# 依赖缺失 -> 可恢复队列（202 pending）
curl -s -X POST localhost:18047/api/density/dependencies -H 'Content-Type: application/json' \
  -d '{"name":"custom-store","ready":false}'
curl -s -X POST localhost:18047/api/density/changes -H 'Content-Type: application/json' \
  -d '{"kind":"custom","tokens":{"rowHeight":42,"spacing":10,"iconSize":17,"fontSize":13.5}}'

# 本地重试；依赖恢复后生效
curl -s -X POST localhost:18047/api/density/dependencies -H 'Content-Type: application/json' \
  -d '{"name":"custom-store","ready":true}'
curl -s -X POST localhost:18047/api/density/queue/ch-0002/retry

# 恢复旧版；存在较新 pending 时返回 409 且不回滚
curl -s -X POST localhost:18047/api/density/recover -H 'Content-Type: application/json' \
  -d '{"restoreRevision":1}'
```

## 并发、队列与恢复规则

- 调节器 `Regulator` 以互斥锁串行化全部修改，每条修改获得单调 `Seq`；生效修改递增 `Revision` 并追加快照，
  50 个并发提交无丢失更新（见 `TestConcurrentModificationsSerialized` 与 `-race`）。
- 提交时校验 `requires` 依赖：任一依赖未就绪则**不生效、不增 Revision**，记录为 `pending`（`queueState:"queued"`、
  `retryable:true`）进入可恢复队列；`clientId` 提供幂等重试。
- `Retry` / `Drain` 按 Seq 顺序重新检查依赖；仍缺失的条目保持待定并留在队列前部。
- `Recover` 先排空队列，再检查目标快照之后是否存在 `status=pending` 的较新修改：存在则返回
  `newer_changes_unprocessed` 与 `blockedBy`，**不做任何旧版回滚**；队列处理完后才允许恢复，
  且恢复以一条新的 `kind=restore` 修订落账，历史快照与审计不被改写。
- 指定 `-data-dir` 时状态、依赖、队列与审计以 JSON 原子落盘，重启后重载待定队列，恢复拦截规则继续生效。

## 目录结构

```
main.go                     入口：路由、静态资源、监听参数
web/embed.go                go:embed 打包 index.html/styles.css/app.js
web/index.html              后台界面结构与稳定测试钩子（id/data-*）
web/styles.css              密度令牌、三档样式、44px 命中区、抽屉/响应式
web/app.js                  密度切换、来源存储、锚点补偿、渲染、队列抽屉
internal/density/model.go   预设目录、令牌边界、请求/响应类型与错误
internal/density/regulator.go  串行提交、来源隔离应用、队列与重试
internal/density/recovery.go   排空与“较新未处理拦截旧版恢复”
internal/density/persist.go    JSON 持久化与重载
internal/density/server.go     HTTP 契约层
internal/density/*_test.go     20+ 单元/HTTP 测试（含并发与恢复）
internal/items/              工单种子数据、异步插入与 HTTP
scripts/smoke.cjs           Playwright 58 项端到端断言
scripts/verify.sh           一键验证入口
```

## 需求对照

- 三档密度切换并调整行高/间距/图标/文字且保持无障碍点击区域：`web/styles.css` 令牌 + `smoke.cjs` 触控审计（≥44px）。
- 切换后选择、展开项、滚动位置保持：`web/app.js` 状态集 + `captureAnchor/restoreAnchor`，冒烟逐项断言。
- 自定义尺寸与默认档位区分、自定义与预设分开记录、重置只清对应来源：双 localStorage 键 + 服务端双来源 + 重置用例。
- 异步插入滚动锚点不跳离当前项：`insertRows` 锚点补偿 + 冒烟顶部/定时插入断言。
- 并发修改、依赖不足转可恢复队列、依赖缺失保留待定、Go 服务输出约定字段且可本地重试：`internal/density` + HTTP 测试 + 抽屉 UI。
- 恢复时较新修改未处理不得直接恢复旧版：`Recover` 拦截规则 + Go 测试 + 409 契约 + 冒烟 UI 报告。
