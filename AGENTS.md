# AGENTS.md

## 项目概述

嵌套弹窗的**返回路径可视化组件**（Nested Return Path Animator，NRPA，
中文名“嵌套返回路径动画器”）：在打开、切页、关闭、取消时记录并标出
**实际焦点来源**与**返回目标**；方向键浏览路径历史且不移动原页面焦点；
内容变化导致返回点失效时高亮记录并回退到**最近合法祖先**，绝不自动跳页顶；
关闭全部弹层后恢复最初触发控件。Go 标准库 mock API 为动画分支提供带
响应版本的结果与服务端台账，前端动画器按批次分别保留成功/失败项，
迟到结果照常入账，重试只补做失败分支，动画提交受世代令牌保护。

Go 后端 + `cmd/server/assets/` 原生 ES Module 前端，**无构建步骤、
无第三方运行时依赖**；`go:embed` 打包前端，单二进制即可运行。

## 目录约定

- `internal/nrpa/`：版本信封/响应头（`version.go`）、并发安全的批次
  分支台账（`ledger.go`）、HTTP 路由与模拟延迟/故障（`server.go`）、
  Go 接口测试（`server_test.go`）。
- `cmd/server/main.go`：入口，`go:embed all:assets` 托管前端 + API，
  `-addr`/`ADDR` 覆盖监听地址（默认 `127.0.0.1:19058`）。
- `cmd/server/assets/index.html`：工作台页面 + 4 个嵌套弹层 + 路径 Dock。
- `cmd/server/assets/styles.css`：布局、弹层、路径图/历史/台账、
  来源/目标/祖先/失效标记动画与 `prefers-reduced-motion`。
- `cmd/server/assets/js/`：
  - `version.js` 前后端共享版本常量与事件/分支元数据；
  - `focus.js` 实际焦点描述符、稳定 key、祖先链、目标解析与恢复；
  - `path-model.js` 纯函数：历史游标、记录、路径树、有效性分类、对账；
  - `animator-core.js` 世代守卫 `EpochGuard` 与分支台账状态机
    （迟到合并、成功/失败分离、`retryFailed` 只跑失败项）；
  - `api-client.js` 版本化 fetch 客户端、Go 远程执行器、本地同构兜底；
  - `viz.js` 路径图/历史列表/详情/台账/对账渲染；
  - `markers.js` 页面标记、祖先徽章、toast；
  - `modal.js` 弹层栈控制器：焦点捕获、切页、关闭/取消/全部关闭、
    内容变更、重置、Tab 陷阱；
  - `app.js` 启动接线、键盘浏览、Dock 控件、自动对账、`window.__NRPA__`。
- `testdata/*.node.test.js`：Node 内置 `node:test` 纯逻辑测试（零依赖）。
- `scripts/smoke.sh`：真实服务 curl/jq 端到端冒烟。

## 编码规则

- Go 仅用标准库；JS 只用原生 ESM 与浏览器 API；测试只用 `node:test`
  与内置模块，`npm test` 必须离线通过。
- 版本常量前后端对齐：`service=nested-return-path-animator`、
  `serviceVersion=1.0.0`、`apiVersion=nrpa/v1`、
  `responseVersion=nrpa-response/1`；所有 `/api/nrpa/*` 响应使用统一信封
  并带 `X-NRPA-*` 对账头。改动分支结果结构时必须升级 `ResponseVersion`
  并同步 `js/version.js`。
- 焦点来源必须在动作处理的最开始用 `captureFocusSource()` 捕获真实
  `document.activeElement`，禁止用“预期按钮”代替；每个记录都要带
  可稳定解析的 `data-focus-key`/id 与祖先链。
- 方向键浏览历史只允许修改游标与 `aria-activedescendant`/样式，
  禁止调用任何 `.focus()` 移动页面或弹层焦点。
- 失效返回点的处理顺序固定为：精确点 → 捕获祖先链由近及远 →
  最近合法祖先（高亮 + 徽章 + `preventScroll` 聚焦）→ 显式 missing；
  任何路径都不得 `scrollTo(0,0)` 或把 body 当恢复目标。
- 动画/关闭的延迟提交必须携带 epoch token，过期令牌的提交一律 no-op；
  弹层隐藏定时器在重新打开时清除，防止旧定时器隐藏新弹层。
- 分支结果按 `batchId/branchId` 独立结算；迟到结果只入账、不丢弃；
  `retryFailed` 只选择 `status==='failed'` 的分支，成功分支不得重跑。
- API 业务失败（如 mock 分支故障）返回 `ok:true` 信封内的
  `branch.status:"failed"`；HTTP/协议错误才是 `ok:false` + 错误码，
  前端不得把失败渲染成成功。
- 保持稳定的 `data-*` 钩子与 `window.__NRPA__` 调试 API，便于
  Playwright/人工对账。

## 测试与运行

```bash
go test ./...                 # Go 信封/版本头/台账/重试/400/404
npm test                      # Node 25 项：焦点描述符、路径模型、动画器状态机
bash scripts/smoke.sh         # 构建并启动真实服务，curl/jq 全链路冒烟（PORT 可覆盖）
go run ./cmd/server           # 默认 http://127.0.0.1:19058/ ，打开后即可视化组件
```

浏览器端到端核验使用缓存的 Playwright + Chromium（开发期脚本在
`/tmp/nrpa-e2e/e2e.mjs`，不进入仓库），覆盖 61 项断言：打开/切页/
三级嵌套的真实来源、方向键游标与焦点不动、取消恢复、成员/根返回点
失效→最近祖先高亮与聚焦、全部关闭恢复最初控件、迟到结果分离保留、
重试仅补做失败分支、与 Go 台账对账一致、epoch 过期不覆盖新操作、
控制台零错误。
