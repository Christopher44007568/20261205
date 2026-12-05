# 嵌套返回路径可视化组件（Nested Return Path Animator）

面向**嵌套弹窗**场景的返回路径可视化实验室：在打开、切页、关闭、取消四个时机，
记录并在页面与路径图上标出**实际焦点来源**（`document.activeElement` 的稳定
描述符）与**返回目标**；提供方向键路径历史浏览（浏览时原页面焦点不动）；
内容变化使返回点失效时高亮失效记录并回退到**最近合法祖先**，绝不自动跳到
页面顶部；关闭全部弹层后恢复最初触发控件。配套 Go 标准库 mock API 在
“嵌套返回路径动画器”响应中标明版本，支持前后端台账对账；动画器对迟到结果
分别保留成功项与失败项，重试只补做失败分支，且动画结束受世代令牌保护，
不会覆盖用户的新操作。

纯本地运行：Go 后端 + 原生 ES Module 前端，无构建步骤、无 npm 依赖。

## 运行

```bash
go run ./cmd/server                 # 默认 http://127.0.0.1:19058/ ；-addr 或 ADDR 可覆盖
# 浏览器打开 http://127.0.0.1:19058/

go test ./...                       # Go：版本信封/响应头、批次台账、成功失败分离、重试、400/404
npm test                            # Node 内置 test runner：25 项纯逻辑测试（焦点/路径模型/动画器）
bash scripts/smoke.sh               # 构建真实服务并 curl/jq 全链路冒烟（PORT=19058 可覆盖）
```

前端资源由 `cmd/server/main.go` 用 `go:embed all:assets` 打包，单个二进制
同时托管页面与 `/api/nrpa/*`。服务不可达时页面自动切换到带相同响应版本的
本地模拟执行器，并在 Dock 明确标注 `local mock`。

## 一分钟体验路径

1. 点击工作台卡片上的「打开『极光看板』返回路径」→ 第一层弹窗打开，
   左下 toast 与右侧路径图/历史记录标出实际来源按钮与返回目标。
2. 在弹窗内切换「成员 / 设置」标签 → 每次切页记录被点击标签的真实焦点。
3. 在「成员」页点某行「编辑成员」→ 第二层弹窗；再点「移除该成员…」→
   第三层确认弹窗，形成 页面 → 项目详情 → 编辑成员 → 确认移除 的嵌套链。
4. 点 Dock「方向键浏览」或聚焦历史列表后按 `←/→`：游标在历史记录间移动，
   `document.activeElement` 不变；`Esc` 先退出浏览模式。
5. 点 Dock「内容变化：移除成员 m-7 行」→ 第二层的返回按钮随内容被删除，
   路径节点与历史项高亮为“祖先”，页面上紫色虚线框标出最近合法祖先
   「成员列表」与徽章；随后取消编辑弹窗，焦点落到成员列表而非跳页顶。
6. 点「内容变化：移除 Alpha 触发卡片」后点「关闭全部弹层并恢复最初控件」：
   根触发卡片已移除，系统高亮并聚焦最近合法祖先「项目列表」。
7. 点「演示：迟到结果 + 失败分支」：台账出现 2 个成功项（其中连线分支迟到
   约 2.2s）与 1 个失败项；点「重试失败分支（仅补做失败项）」只重发
   `ancestor-check` 一个分支，成功项不重跑；点「立即对账」与 Go 台账核对
   状态与 `responseVersion`。

## 目录结构

```
go.mod                              module nrpa（Go 1.23，仅标准库）
package.json                        npm test 只跑 node:test，无第三方依赖
cmd/server/main.go                  入口：go:embed 前端、路由、优雅退出、addr/ADDR
internal/nrpa/
  version.go                       服务/API/响应版本常量与统一信封、错误体
  ledger.go                         并发安全批次台账：分支独立结算、成功/失败桶、单调 seq
  server.go                         /api/health 与 /api/nrpa/* 路由、模拟延迟/故障、版本头
  server_test.go                    信封/头/批次/成功失败/迟到/校验/重试幂等测试
cmd/server/assets/
  index.html                        工作台（3 张项目卡+工具区）、4 个弹层、路径 Dock、toast
  styles.css                         全部样式与标记/绘制动画、响应式、reduced-motion
  js/version.js                     与 Go 对齐的版本常量、事件/分支元数据
  js/focus.js                       焦点描述符、稳定 key、祖先链、目标解析与恢复
  js/path-model.js                  记录/游标/路径树/有效性分类/台账对账（纯函数）
  js/animator-core.js               EpochGuard + ReturnPathAnimator 状态机
  js/api-client.js                  版本化客户端、Go 远程执行器、本地兜底执行器
  js/viz.js                         路径图、历史列表/详情、分支台账、对账渲染
  js/markers.js                     页面来源/目标/祖先标记、浮动徽章、toast
  js/modal.js                       弹层栈控制器与全部交互编排
  js/app.js                         启动接线、键盘、Dock、自动对账、window.__NRPA__
testdata/
  focus.node.test.js                描述符/标签优先级/祖先回退分类（7 项）
  path-model.node.test.js           游标边界/尾部跟随/路径树/对账（10 项）
  animator.node.test.js             世代守卫/迟到合并/分离保留/重试只跑失败（8 项）
scripts/smoke.sh                    真实服务 curl/jq 冒烟（版本头、批次、迟到、重试、静态资源）
AGENTS.md                           协作约定与编码规则
```

## 需求对照

| 需求 | 实现位置与行为 |
| --- | --- |
| 嵌套弹窗返回路径可视化 | 4 个可嵌套弹层（项目详情 → 成员编辑 → 确认移除；项目详情 → 审计报告）；Dock「当前嵌套路径」树按深度绘制 页面→弹层 节点与事件边，节点带有效/祖先/失效徽章 |
| 打开/切页/关闭/取消标出实际焦点来源与返回目标 | `modal.js` 在每个动作起点 `captureFocusSource()`；记录含 `source`（tag/label/selector/key/祖先链）、`destination`、`returnTarget`；页面上对真实控件加 `nrpa-mark-source/target` 脉冲，历史详情展示完整描述符 |
| 方向键查看路径历史 | 历史列表 `role=listbox` + `aria-activedescendant`；聚焦列表或开启「方向键浏览」后 `←/→/↑/↓` 移动游标；处理器只改状态与样式，不调用 `.focus()`；E2E 断言箭头期间 `activeElement` 不变 |
| 失效返回点高亮，不自动跳顶部 | 内容变化移除触发节点后，记录/图节点置 `data-validity="invalid|ancestor"` 并脉冲；`resolveReturnTarget` 沿捕获祖先链找最近合法祖先，加紫色虚线框 + 徽章 + `preventScroll` 聚焦；全程无 `scrollTo(0,0)`（E2E 监听 `window.scrollTo` 断言） |
| 每次打开/切页/关闭保存实际焦点来源 | 四类事件都生成不可变 `PathRecord`（seq/kind/epoch/batchId）；关闭时若真实焦点在层外（如点 Dock），回退到该层 `focusin` 跟踪的最后焦点 |
| 方向键浏览不移动原页面焦点 | 游标为纯模型索引（`path-model.moveCursor`）；渲染层仅更新 `data-cursor`/`aria-selected`；Node 测试与 Playwright 双重验证 |
| Go mock API 在动画器中标明响应版本 | 统一信封 `{ok,service,version,apiVersion,responseVersion,responseSeq,requestId,data,error}` + 响应头 `X-NRPA-Service/Version/API-Version/Response-Version/Response-Seq/Request-Id`；前端徽章与台账每项显示 `nrpa-response/1`，对账面板比对状态与版本 |
| 失效时高亮最近合法祖先 | `focus.resolveReturnTarget` / `path-model.classifyTarget`（纯函数 + Node 测试）；Demo 覆盖根卡片移除（→`项目列表`，距离 2）与成员行移除（→`成员列表`，距离 2） |
| 动画结束不能覆盖用户新操作 | `EpochGuard` 每次操作 `beginEpoch()`；延迟提交经 `commitIfCurrent(token)`；弹层隐藏定时器在重开时清除；迟到分支结算只入台账，视觉提交按旧 epoch 丢弃（Node + E2E 验证） |
| 关闭全部弹层后恢复最初触发控件 | `closeAll()` 自顶向下记录各层关闭，最后对 `rootOpener`（首个打开动作捕获的触发控件）解析并恢复焦点；有效则聚焦原控件，失效则走祖先回退 |
| 迟到结果分别保留成功项和失败项 | `ReturnPathAnimator.settle` 按分支独立写入 `succeeded`/`failed` 快照；demo 批次含 2.2s 迟到成功与即时失败；Go 台账同样分桶持久化 |
| 重试只补做失败分支 | `retryFailed(batchId)` 仅选 `status==='failed'` 的分支并重跑；Node 测试断言成功分支调用次数不变、失败分支 attempts=2；E2E 拦截 fetch 断言重试窗口只有 1 个 `ancestor-check` 请求 |

## HTTP 接口

所有 `/api/nrpa/*` 响应返回统一版本信封，并携带 `X-NRPA-*` 版本头。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查 + 版本信息 |
| `GET` | `/api/nrpa/version` | 动画器/服务/API/响应版本、事件类型与分支状态枚举 |
| `POST` | `/api/nrpa/batches` | 创建动画批次与分支计划 `{batchId,epoch,trigger,branches[]}`；已结算批次重复创建幂等 |
| `POST` | `/api/nrpa/branches/resolve` | 执行单个分支 `{batchId,branchId,delayMs,fail,attempt,...}`；服务端按 `delayMs` 模拟延迟，`fail:true` 返回**领域失败**（信封 `ok:true`，`branch.status:"failed"` + 错误码）；未知批次自动登记（迟到结果不丢） |
| `GET` | `/api/nrpa/batches` | 全部批次快照（最新在前） |
| `GET` | `/api/nrpa/batches/{id}` | 单批次台账：分支记录、`succeededIds/failedIds/pendingIds` 与每分支 `responseVersion/responseSeq/attempts` |
| `GET /`、`GET /js/*`、`GET /styles.css` | 静态资源 | `go:embed` 托管 `cmd/server/assets` |

错误响应为 `{ok:false,error:{code,message,details}}` 与正确 HTTP 状态
（`400 missing_branch/empty_branches/bad_request`、`404 batch_not_found`）。

## 状态机与动画器设计

- **世代（epoch）**：每次打开/切页/关闭/重试/演示都推进 `EpochGuard`；
  动画相位提交与 CSS 收尾只在令牌仍为当前世代时生效。迟到的 API 结果
  永远写入批次台账（成功/失败各自保留），但携带旧 epoch 的视觉提交被跳过。
- **分支台账**：一个路径事件生成标准三分支计划 `source-mark`（焦点来源
  标记）、`target-link`（返回连线）、`ancestor-check`（失效/祖先校验）；
  分支并发执行、互不阻塞；执行器可注入（浏览器用 Go fetch 执行器，
  离线用同版本本地定时器执行器，Node 测试用延迟可控的假执行器）。
- **重试语义**：故障注入视为首次尝试；`retryFailed` 只重发失败分支，
  重试时执行器按 `attempt>1` 解除一次性故障，失败项转为成功并保留
  `attempts` 计数；成功分支不会产生新请求。
- **焦点恢复**：关闭单层时恢复该层 `opener`；全部关闭时恢复 `rootOpener`。
  解析顺序为精确 `data-focus-key/id/data-control-id` → 捕获祖先链
  （卡片/列表/区域，近→远）→ 根区域；命中祖先时给其临时 `tabindex=-1`
  并以 `preventScroll` 聚焦，配合紫色虚线动画与固定徽章说明。
- **键盘**：`Esc` 优先退出历史浏览，否则取消顶层弹层；Tab 在焦点位于
  顶层弹层内时做循环陷阱，焦点在 Dock/页面时不拦截。

## 测试与验证

- `go test ./...`：版本信封与全部 `X-NRPA-*` 头、版本常量、批次创建、
  成功/失败/迟到分支入账与分桶、400/404、未知批次自动登记、
  重试仅失败分支且成功分支 attempts 不变、响应序号单调。
- `npm test`（Node 24 原生 test runner，25 项）：
  - 焦点描述符的 accessible-name 优先级、稳定 key、祖先链；
  - 精确/最近祖先/全失效三类目标分类（注入式注册表）；
  - 历史游标边界、尾部跟随、选择不可变更新、路径树视图模型；
  - 台账对账的一致/状态漂移/版本漂移/缺项；
  - `EpochGuard` 陈旧提交拒绝、批次全成功、成败分离、乱序/迟到结果保留、
    重试只跑失败分支（含多失败与抛错）、订阅迟到标记。
- `bash scripts/smoke.sh`：构建二进制 → 启动 `:19058` → 校验版本头与
  中文动画器名 → 建批 → 成功/失败/迟到分支 → 台账分桶 → 400/404 →
  失败分支重试 `attempts==2` 且全成功 → 嵌入的 `index.html`/`app.js`/
  `styles.css` 可访问。
- 开发期 Playwright + 缓存 Chromium 的 61 项浏览器断言全部通过
  （真实点击/键盘、`window.__NRPA__` 状态钩子、fetch 拦截、截图人工
  核对），覆盖上述全部交互与“控制台零错误”。

## 调试钩子

页面暴露 `window.__NRPA__`：`state()`（记录/游标/栈/内容版本）、
`history.move/select/cursor`、`setBrowse`、`stack.open/switchPage/close/
cancelTop/closeAll`、`content.mutateRoot/restoreRoot/mutateMember/reset`、
`animator.snapshot/batches/retryFailed/runDemo/epoch/isCurrentEpoch`、
`reconcile()`、`focus.capture/resolve`，以及 `controller`/`animatorInstance`
本体，便于自动化对账与二次开发。
