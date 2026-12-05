# 浏览器语言协商模拟器（Browser Language Negotiation Simulator）

输入 `Accept-Language` 风格的用户偏好列表与本地可用语言集合，逐阶段展示
语言协商过程：权重排序、无效权重与重复语言规范化、地区/脚本变体逐级回退、
用户手动覆盖与撤销、按版本区分的协商结果，以及两处并行改动的 Git 版本核查台
（比对后续提交 → 闸门解锁 → 隔离工作树恢复旧版本 → 后台刷新并列冲突版本）。

后端是纯标准库 Go HTTP 服务（`internal/negotiate` 引擎 + `internal/api` +
`internal/gitinfo`），前端是无构建步骤的原生 HTML/CSS/ES Module
（`web/`），并附带一份与 Go 引擎同规则的 JS 镜像（`web/negotiate.js`）及
Node 测试，用于浏览器侧交叉核对。

## 运行

```bash
go test ./...          # Go 引擎 / API / Git 闸门测试（含 -race 可过）
node --test            # JS 镜像规则测试（7 项）
go run ./cmd/server    # 默认监听 :8080；可用 ADDR=127.0.0.1:18015 覆盖
# 浏览器打开 http://localhost:8080/
```

前端也可直接由 Go 服务从磁盘 `web/` 目录托管（改静态文件刷新即生效）；
二进制另通过 `//go:embed` 内嵌前端，脱离源码目录运行也能打开页面。

## 快速体验路径

1. 页面默认载入「富场景」：`zh-Hant-TW` 变体链 + 无效权重 `ja-JP;q=bad` +
   重复 `zh` 合并；右侧立即给出 `v2` 结果、规范化报告与逐级轨迹。
2. 左侧切换 **协商版本**（v1 / v2-region / v2-normalize / v2），观察同一输入
   在四个版本下的不同选择；顶部徽章显示 JS 镜像与 Go 结果是否一致。
3. 勾选/取消 **本地可用语言** 或切换预设，结果立即重算；在 **手动覆盖** 中选择
   任一可用语言并「应用覆盖」，结果变为 `manual_override`；点「撤销覆盖」恢复自动协商。
4. 打开 **⑤ Go 服务失败响应演练**，勾选故障注入（500/503/504）后触发请求，
   页面展示结构化失败信封（错误码、版本、可重试标记、原始 JSON），可重试或关闭故障重试。
5. 点 **后台刷新全部版本**，观察进度步骤；完成后出现「冲突版本并列核查」矩阵，
   每个版本可展开完整轨迹，并列出两两版本的选择/层级分歧。
6. 在底部 **版本核查台** 打开改动 A（`change/region-variant`）与 B
   （`change/weight-normalize`）的 diff，在弹窗中勾选「已逐项审阅」并确认；
   两个后续提交都比对后恢复按钮解锁，点击后服务端在
   `.restore-worktrees/` 下创建隔离工作树与恢复分支（含核查清单与 marker 提交），
   随后自动触发后台刷新，把恢复的 v1 与各新版本并列核查。

## 目录结构

```
cmd/server/main.go            # HTTP 入口：路由、静态托管、ADDR/WEB_DIR/REPO_ROOT
internal/negotiate/
  types.go                    # Request/Result/TraceStep/Report 等版本化契约
  tag.go                      # BCP-47-ish 标签解析与规范化、条目切分
  parse.go                    # Accept-Language 权重解析 + v1 遗留解析器
  catalog.go                  # 内置语言目录、中文标签、可用集合预设
  fallback.go                # SimpleChain(v1) 与 ChainLeveled(地区/脚本逐级链)
  normalize.go                # 无效权重修复/钳制/精度 rounding、重复 max_q 合并
  engine.go                   # 版本注册表 v1/v2-region/v2-normalize/v2 + 分发
  profile.go                  # 各档案流水线、轨迹生成、覆盖优先级、NegotiateAll
  *_test.go                   # 种子测试 + 25 项引擎/集成测试
internal/api/
  envelope.go                 # 统一响应信封与故障映射（500/503/504/400）
  server.go                   # 路由、日志、panic 恢复、静态/MIME
  negotiate_handler.go        # POST /api/negotiate、POST /api/refresh、任务轮询
  refresh.go                  # 后台任务管理器 + 冲突矩阵 BuildConflictMatrix
  git_handlers.go             # /api/git/overview|compare|restore
  handlers_test.go            # httptest 端到端 API 测试
internal/gitinfo/
  git.go / overview.go        # 只读 Git 概览、diff 比对、worktree 解析
  restore.go                  # 比对闸门 + 隔离 worktree 恢复（GateError→409）
  git_test.go                 # 真实场景仓库 + 临时仓库闸门测试
web/
  index.html styles.css app.js # 模拟器界面（原生 JS，无构建）
  negotiate.js                # Go 引擎的 ESM 镜像（Node 测试 + 页面核对）
  web.go                      # //go:embed 内嵌前端
tests/negotiate.mirror.test.mjs # JS 镜像规则测试（node:test）
```

## HTTP API（Go 本地服务）

所有响应使用统一信封 `{ ok, schemaVersion, requestId, servedBy, data, error }`；
失败时 `ok=false` 且 `error={ code, message, version, fault, retryable }`。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查与支持的版本列表 |
| GET | `/api/versions` | 版本注册表（id、标签、档案、Git 修订、是否当前） |
| GET | `/api/catalog` | 内置语言目录、中文标签、可用集合预设与层级文案 |
| POST | `/api/negotiate` | 执行协商；体为 `Request`，可选 `fault:"500\|503\|504\|400"` 注入失败（也支持 `?fault=`） |
| POST | `/api/refresh` | 提交后台刷新任务，对同一输入跑全部四个版本，返回 `jobId`（202） |
| GET | `/api/refresh/jobs/{id}` | 轮询进度/步骤/完整结果与 `matrix` 冲突并列报告 |
| GET | `/api/git/overview` | 基线、两处并行改动（分支/提交/文件统计）、恢复分支、worktree |
| GET | `/api/git/compare?base=&head=` | 提交间 `--numstat/--name-status` 与完整 unified diff |
| POST | `/api/git/restore` | 比对闸门后的旧版本恢复；体 `{target, compared[], note}`；未比对齐返回 409 `COMPARE_GATE_REQUIRED` 与缺失提交 |
| GET | `/` 与 `/app.js` 等 | 托管 `web/` 前端（磁盘优先，内嵌兜底） |

`POST /api/negotiate` 请求体示例：

```json
{
  "preferencesText": "zh-Hant-TW;q=0.9, zh;q=0.1, zh;q=0.9, ja-JP;q=bad",
  "available": ["zh-Hant", "zh", "en"],
  "version": "v2",
  "override": ""
}
```

`version` 取值：`v1`（基线遗留）、`v2-region`（并行改动 A：逐级变体链）、
`v2-normalize`（并行改动 B：规范化）、`v2`（两者合并的当前默认；空值在 API 层按 v2）。
返回的每个 `Result` 都带 `version/versionLabel/profile`，因此同一输入的不同
修订结果可直接并列核查。

## 需求对照

- **输入偏好列表与可用语言**：`web/index.html` ①② 区；`internal/negotiate/parse.go`
  与 `catalog.go`；预设 `standard/zh-en/eastasia/europe/all/minimal` + 目录勾选 + 自定义标签。
- **逐级回退结果展示**：`fallback.go` 的 `SimpleChain`/`ChainLeveled`；
  `profile.go` 的 `walkPreferences` 为每个候选生成 `TraceStep`；前端 `renderTrace`
  渲染链条可视化、层级徽章（exact/region/script/primary/default）与逐行原因。
- **地区变体选择与逐级回退**：`zh-Hant-TW → zh-Hant(地区/去地区) → zh(脚本/主语言)`；
  不支持的地区变体不会跳级；`fallback_chain_test.go` 与 `integration_test.go` 锁定行为。
- **无效权重与重复语言安全处理**：`normalize.go` 对非法权重默认 q=1 并记录
  `defaulted`，越界钳制 `clamped`，超 3 位小数 `rounded`，q=0 `excluded`；
  重复规范标签按 `max_q` 合并并保留 `dropped/mergedFrom` 来源；报告经
  `Result.Report` 与前端报告表展示。v1 保留遗留行为（静默按 1、首次胜出）用于版本对比。
- **用户覆盖优先且可随时撤销**：`engine.go`/`profile.go` 的 `applyOverride`；
  覆盖标签必须在可用集合内，否则拒绝并告警、保持自动结果；`Result.autoSelected`
  始终保留自动参考；前端应用/撤销按钮与状态徽章。
- **切换可用集合重算**：预设、勾选、移除、自定义添加均立即以新集合调用
  `/api/negotiate`；`TestSwitchingAvailableSetRecomputes` 验证。
- **Go 提供失败响应、结果按版本区分**：`envelope.go` 的 `faultSpecFor` 与
  `negotiate_handler.go`；四档案分发见 `engine.go`；API 测试覆盖 500/503/504 与未知版本 400。
- **两处同时改动 + 恢复旧版本先比对后续提交**：仓库预置分支
  `change/region-variant`（A `359706d`）与 `change/weight-normalize`（B `f2fa1b0`），
  基线 `3d9d462`；`internal/gitinfo` 读取真实 Git，前端版本核查台要求打开两个 diff
  并逐项确认后才解锁；`Restore` 服务端再次校验两个后续提交均为基线后裔且与分支尖端一致，
  否则 409；通过后在隔离 worktree 恢复 `3d9d462` 树并写核查清单/marker 提交。
- **后台刷新完成后冲突版本并列可核查**：`internal/api/refresh.go` 的异步任务与
  `BuildConflictMatrix`；前端轮询进度并渲染四版本并列矩阵、冲突高亮、两两分歧标签、
  每版本完整轨迹展开。
- **浏览器镜像可核查**：`web/negotiate.js` 1:1 移植规则，`tests/negotiate.mirror.test.mjs`
  7 项测试；页面每次 Go 返回后做选中与命中链比对并显示一致性徽章；Go 不可达时降级镜像。

## Git 场景说明

本工作区的 Git 历史即任务场景（由构建器预置）：

- `1ec678c` 初始提交；`3d9d462` `feat(negotiate): v1 基线语言协商引擎`（恢复目标）。
- `change/region-variant` → `359706d`：并行改动 A，新增 `ChainLeveled` 与链条测试。
- `change/weight-normalize` → `f2fa1b0`：并行改动 B，新增 `normalize.go` 与测试。
- `restore/negotiation-negotiation-baseline-v1-...` → `566c7da`：既有恢复标记分支，
  提交信息记录了“先比对 f2fa1b0c、359706dd 两个后续提交”的流程。

模拟器的版本核查台通过 `git` 只读命令读取上述引用；执行恢复时创建
`restore/negotiation-baseline-v1-<纳秒>` 新分支与 `.restore-worktrees/restore-<纳秒>`
隔离工作树（该目录已在 `.gitignore`），不重写主工作树。可用 `REPO_ROOT` 指定仓库根。

## 测试

- `go test ./...`：25 个 negotiate 测试（含四档案冲突矩阵、规范化、覆盖、集合切换）、
  gitinfo 闸门/临时仓库测试、api httptest 全流程（含异步矩阵与故障码）；
  `go test -race ./...` 同样通过。
- `node --test`：JS 镜像 7 项规则测试。
- 手工验证：启动服务后用 `curl` 调用 `/api/negotiate`、`/api/refresh`、
  `/api/git/overview|compare|restore`，或直接在浏览器按“快速体验路径”操作。

## 备注

- 仅使用 Go 标准库与原生前端，无第三方依赖、无构建步骤；`go.mod` 声明 `go 1.27`。
- 服务默认绑定 `:8080`；并行环境可用 `ADDR=127.0.0.1:18015` 之类端口避免冲突。
