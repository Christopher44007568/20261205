# 本地工作区 · 统一状态中心（uid5-0055）

为三个本地工作区（项目 / 文档 / 工单）实现统一的四类页面状态：**空数据、加载失败、搜索无结果、无权限**。
每种状态都由 Go 本地 HTTP 服务的模拟器切换，并给出**互不相同的原因文案与下一步动作**；
重试保留当前关键词与筛选；错误摘要进入屏幕阅读器可感知的 `aria-live` 通知；恢复后焦点回到原操作位置；
切换状态不会覆盖已成功加载的页面数据。空状态内置“行动引导器”，其结果始终附带 `source`、`version`、`failureBranch`，
并通过乐观版本号处理并发修改冲突。

## 快速开始

需要 Go 1.27+（仅用标准库，无第三方依赖）：

```bash
# 方式一：直接运行（默认 127.0.0.1:18080；端口被占用时自动回退到随机空闲端口并打印实际地址）
go run ./cmd/server

# 方式二：构建单二进制（前端通过 go:embed 内嵌）
make build && ./bin/server -addr 127.0.0.1:18080

# 打开浏览器访问日志中的地址，例如 http://127.0.0.1:18080/
```

也可用 `ADDR=127.0.0.1:0 go run ./cmd/server` 让系统分配端口。

## 一键验证

```bash
make test     # gofmt 检查 + go vet + go test ./...（含四状态契约与并发冲突测试）
make smoke    # 启动服务并运行 scripts/smoke-api.mjs（32 项 API 契约检查）
make e2e      # 运行 scripts/e2e.mjs（Playwright + 本地 Chromium，68 项浏览器交互检查）
make verify   # 以上全部（scripts/verify.sh 同效）
```

E2E 脚本会自动寻找 `/home/hj/pwtest/node_modules/playwright` 与缓存 Chromium；
也可用 `PLAYWRIGHT_DIR`、`CHROME_PATH`、`BASE_URL` 环境变量覆盖。

## 目录结构

```
cmd/server/main.go            # 入口：路由装配、信号优雅关闭、端口占用回退
internal/domain/              # 三个工作区、种子数据、过滤、四状态原因/下一步文案
internal/simulator/           # 线程安全的场景模拟器（5 档页面场景 + 3 档引导样例模式）
internal/guide/store.go       # 版本化行动引导：乐观并发修改、冲突信息、修改历史、空结果样例
internal/api/                 # HTTP 处理器、统一信封、运行时数据存储、Go 测试
web/                          # 内嵌前端：index.html + assets（原生 JS/CSS，无构建步骤）
  assets/a11y.js              # Announcer(aria-live) + FocusKeeper(焦点记录/恢复)
  assets/state-view.js        # 统一状态渲染器（加载骨架/列表/四类状态面板 + SVG 图标）
  assets/guide-panel.js       # 空状态行动引导面板 + 并发修改演示与分支日志
  assets/app.js               # 工作区标签、筛选查询编排、模拟器联动、对话框
scripts/smoke-api.mjs         # Node fetch API 契约冒烟
scripts/e2e.mjs               # Playwright 端到端验收
scripts/verify.sh             # 全量校验脚本
```

## 状态矩阵（每种状态原因与下一步均不同）

| 场景（模拟器） | HTTP | `failureBranch` | 原因要点 | 下一步动作 |
| --- | --- | --- | --- | --- |
| `normal` 正常 | 200 | `none` | 返回真实过滤后的记录 | 列表 / 筛选 / 新建 |
| `empty` 空数据 | 200 | `empty-data` | 工作区全新、无任何记录 | 创建第一条、查看行动引导、导入样例 |
| `error` 加载失败 | 500 | `load-error` | Go 服务注入的 500 故障，可重试 | 重试（保留查询）、模拟恢复服务、打开模拟器 |
| `no-results` 搜索无结果 | 200 | `search-no-results` | 原因回显关键词与筛选；模拟器注入或真实过滤为空 | 清空条件、修改关键词、按当前条件重试 |
| `forbidden` 无权限 | 403 | `forbidden` | 模拟访客身份未授权 | 申请权限、模拟管理员授权后重试、切换工作区 |

前端按响应中的 `error.failureBranch` / `notice.branch` 解析状态，渲染同一个 `StateView` 组件；
模拟器场景通过 `POST /api/simulator/scenario` 服务端切换，前端不伪造状态。

## HTTP API 摘要

- `GET /api/health` — 健康检查。
- `GET /api/workspaces` — 三个工作区摘要与记录数。
- `GET /api/workspaces/{id}/items?q=&status=` — 列表/过滤；按模拟器场景返回四状态分支。
- `POST /api/workspaces/{id}/items` — 新建记录（运行时存储，版本号递增）。
- `POST /api/workspaces/{id}/import-sample` — 导入 Go 内置样例集。
- `POST /api/workspaces/{id}/access-requests` — 提交本地模拟权限申请。
- `GET /api/simulator` — 当前模拟器快照（场景、引导模式、版本）。
- `POST /api/simulator/scenario` — `{workspace: "all"|"projects"|..., scenario}`。
- `POST /api/simulator/guide-mode` — `{mode: "normal"|"empty"|"error"}`。
- `POST /api/simulator/reset` — 全部恢复默认。
- `GET /api/action-guide?workspace=projects&mode=normal|empty|error` — 行动引导结果。
- `POST /api/action-guide/modify` — 乐观并发修改，体含 `expectedVersion`。
- `GET /api/action-guide/history?workspace=projects` — 版本/冲突历史。

## 空状态行动引导与并发修改

`/api/action-guide` 的每个结果（成功、空样例、错误、冲突）都包含三件套：

- `source`：引导内容来源，如 `builtin-seed`、`local-editor`、`go-empty-sample`、`go-local-guide-service`；
- `version`：引导文档的单调版本号，每次成功修改 +1；
- `failureBranch`：本次结果走的分支 —— `none` / `empty-result`（Go 样例提供器反馈空结果）/
  `service-error`（样例源反馈错误，HTTP 500）/ `version-conflict`（并发修改版本冲突，HTTP 409）。

Go 服务在正常引导中内嵌 `emptySample`（`items: []`、`count: 0` 的空结果样例）；
`mode=empty` 时引导进入 `empty-result` 分支并返回兜底行动；`mode=error` 时返回可重试错误摘要。

并发修改采用乐观锁：`POST /api/action-guide/modify` 携带 `expectedVersion`，
与当前版本不一致时返回 409 及 `conflict.currentVersion` / 当前文档，**不会覆盖**对方修改。
页面空状态内的“模拟并发修改（3 路同版本）”按钮会并发提交 3 个请求，
日志逐条展示每路的 `source / version / failureBranch`（固定 1 路成功、2 路 `version-conflict`）。
`internal/api/server_test.go` 用 8 路并发验证了同一契约。

## 可访问性与焦点策略

- 错误摘要同时出现在可见的“错误摘要”框与 `#srAlert`（`role="alert"` + `aria-live="assertive"`）；
  普通状态变化进入 `#srAnnouncer`（`aria-live="polite"`），文本含原因、错误代码与下一步。
- 每次查询记录触发元素（按钮/输入/标签）为“原操作位置”；状态面板标题 `#stateHeading` 为 `tabindex="-1"`，
  进入失败/空/无结果/无权限时焦点移至标题以便屏幕阅读器衔接。
- 重试复用当前输入框与筛选值（并按最近查询快照请求）；重试成功恢复焦点到原始触发控件
  （如 `#refreshBtn` 或搜索框），E2E C6/F2 对此有断言。
- 跳转链接、可见 `:focus-visible` 轮廓、`aria-selected` 标签页与方向键切换、对话框焦点管理、
  `prefers-reduced-motion` 均已覆盖；图标全部为带 `aria-hidden` 的内联 SVG。

## 数据保留

前端按工作区保存 `lastGood`（最近一次成功响应）与独立筛选状态；模拟器切到空/失败/无权限/无权限场景
只改变响应分支，不写入也不清空 `lastGood`。状态面板会提示“已保留上次成功加载的 N 条数据”，
`window.__app.getLastGood(workspaceId)` 可在控制台或自动化中核验。
