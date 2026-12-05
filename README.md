# 指针手势冲突协调器（Pointer Gesture Conflict Coordinator）

一个同时支持**横向滑动、纵向滚动、长按拖拽**的触控界面：嵌套区域在指针越过
移动阈值后，按**方向 + 层级**协商唯一接管者并正确协商 Pointer Capture；
提供完整的键盘与鼠标等价操作；用户取消或系统抢占指针时恢复原状态；
手势结束清理捕获，同一指针事件绝不会被两个区域重复处理。

本地测试协调器时，前端协调台的每个步骤都经 **Go 标准库请求代理**转发到
同进程启动的**本机故障注入上游**（仅监听 `127.0.0.1` 随机端口），
代理对 `429/5xx/网络错误` 做最多 3 次尝试 + 短退避重试；全程不访问外部服务。
协调步骤失败会关闭协调器会话，此后到达的回包由代际门（`SessionGate`）
一律忽略。

## 需求落点

- **三种手势同屏**：顶部 14 项横向标签条（`#tab-strip`）、外层纵向滚动区
  （`#vertical-scroller`）、6 个可长按排序的任务条目（`#drag-list`），
  每个条目内嵌一个 6 张幻灯片的横向轮播（`h-carousel-1..6`）。
- **阈值后接管**：`pointerdown` 只记录起点与候选链；累计位移达到
  `8px`（`GESTURE_CONFIG.moveThresholdPx`）才用 `dominantAxis` 判定主轴；
  长按需按住 `420ms` 且位移 ≤ `10px` 才“武装”，武装后第一次越阈移动
  才进入拖拽接管（手柄则是越阈即拖拽）。
- **方向 + 层级协商**：候选链按 `event.target` 向上收集，最内层在前；
  仲裁优先级为 `长按武装 > 拖拽手柄 > 方向平移`。例如轮播内横向拖动归
  `h-carousel`，同一位置纵向拖动穿透给 `vertical-scroller`；条目标题区
  快速纵拖归外层滚动，按住不动后拖动归 `drag-list`。
- **Pointer Capture 协商**：唯一胜者调用 `setPointerCapture(pointerId)`
  捕获到自己的区域元素；`pointerup/cancel` 时 `releasePointerCapture`
  并清空会话。触摸指针在 `pointerdown` 目标上有隐式捕获，胜者改捕时
  原目标收到的 `lostpointercapture` 被识别为正常捕获转移，只有
  “我方捕获元素”意外丢捕获才按系统抢占处理。
- **单一事件通路**：`GestureCoordinator` 是舞台内唯一的 Pointer Events
  监听器，区域只声明能力（`panX/panY/drag`）与控制器，不各自绑指针事件；
  每次 `pointermove` 只路由给当前唯一 owner，E2E 断言路由计数只有一个键。
- **取消 / 抢占恢复**：`pointercancel`、我方捕获元素的意外
  `lostpointercapture`、`window blur`、`document.visibilitychange`
  （隐藏）、`Esc` 都会取消进行中的手势：拖拽按启动快照还原稳定顺序与
  样式/占位符，平移把 `scrollLeft/scrollTop` 回滚到手势起点。
- **键盘等价**：列表项 roving tabindex；`Space/Enter` 拾起键盘拖拽，
  `↑/↓/Home/End` 排序（移动后保持焦点），`Enter/Space` 放下，`Esc`
  恢复；`Alt+↑/↓` 即时换位；轮播轨道与标签条支持 `←/→/Home/End`；
  纵滚区支持 `↑/↓/PageUp/PageDown/Home/End/Space`；每条目另有
  “上移/下移”按钮与轮播箭头、标签点击等鼠标等价操作。
- **代理重试与关闭后回包门**：Go `RetryProxy` 记录每次尝试的状态/耗时；
  前端 `CoordinationLab` 用 `SessionGate`（runId + closed）校验每个回包，
  步骤失败 → `gate.close('step-failed:<id>')` → 自动发送的迟到探针与
  手动探针在关闭后的回包全部记为 `ignored`，不写入任何步骤状态。

## 目录结构

```
cmd/server/main.go              # 入口：-addr / PORT / -web-dir，信号优雅关闭
internal/gesturelab/
  model.go                      # 5 步计划、9 个区域契约、阈值常量
  upstream.go                   # 本机故障注入上游（flaky/forceFail/delay/计数）
  proxy.go                      # RetryProxy：重试策略、退避、AttemptLog、信封合并
  handlers.go                   # /api/health /plan /regions /thresholds /proxy/*
  proxy_test.go                 # 重试成功/耗尽/4xx 不重试/ctx 取消
  handlers_test.go              # 全链路 HTTP 契约（真实本机 Upstream）
web/
  embed.go                      # //go:embed 内嵌全部前端资源
  index.html                    # 页面结构与全部稳定钩子（id/data-*/ARIA）
  styles.css                    # 布局、手势态、拖拽占位、协调台、响应式
  js/kernel.js                  # 纯内核：主轴/仲裁/排序/落点/SessionGate
  js/coordinator.js             # GestureCoordinator：指针状态机 + 捕获 + 拖拽
  js/seed.js                    # 样例数据、列表/轮播渲染、轮播按钮
  js/keyboard.js                # 键盘等价操作分发
  js/lab.js                     # 协调台：代理客户端、计划运行、回包门控
  js/app.js                     # 装配、顺序状态、焦点、window.__gestureApp
test/
  gesture-kernel.test.mjs       # node:test 纯内核 12 项
  verify.mjs                   # Playwright 端到端 54 项（可自动拉起 Go 服务）
package.json
```

## 运行

```bash
go run ./cmd/server                       # 默认 127.0.0.1:18040
# 或指定端口 / 从磁盘读前端（开发热改）：
PORT=18040 go run ./cmd/server
go run ./cmd/server -addr 127.0.0.1:18040 -web-dir web
```

打开 <http://127.0.0.1:18040/> 。服务用 `//go:embed` 单进程同源提供页面与 API，
默认只绑定回环地址；模拟上游是进程内另一个 `127.0.0.1:0` 端口服务。

## 测试

```bash
go test ./...                 # Go 契约/重试/嵌入资源测试
npm run test:kernel           # node:test 纯内核（仲裁、排序、SessionGate）
npm run test:go               # 等价于 go test ./...
npm run test:e2e              # Playwright 54 项；无 BASE 时自动 go run 拉起服务
npm test                      # Go 测试 + 内核测试
```

E2E 也可指向已运行的服务：

```bash
go run ./cmd/server &
BASE=http://127.0.0.1:18040 node test/verify.mjs
```

`test/verify.mjs` 自动探测 `/home/hj/.cache/ms-playwright` 下的 Chromium 与
`/home/hj/pwtest/node_modules/playwright`；覆盖：契约与 DOM 区域一一对应、
鼠标/CDP 真实触摸横滑、纵滚/滚轮/PageDown、嵌套方向穿透与最内层优先、
唯一路由计数与捕获清理、长按/手柄拖拽提交、`pointercancel`/`Esc` 恢复、
键盘拖拽全链路与焦点保持、Alt 与按钮等价操作、代理 flaky 重试成功/耗尽
502、失败关闭后自动+手动迟到回包被忽略、运行中关闭中止、重置恢复、
全程无外部请求与未捕获异常。

## HTTP 契约

- `GET /api/health` → `{ok:true, service:"pointer-gesture-conflict-coordinator", mode:"local-only"}`
- `GET /api/coordinator/plan` → 5 步计划、阈值 `{moveThresholdPx:8,longPressMs:420,longPressSlopPx:10}`、代理策略 `{maxAttempts:3,...}`
- `GET /api/regions` → 9 个区域描述（`tab-strip`、`vertical-scroller`、`drag-list`、`h-carousel-1..6`），与 DOM `data-region-id` 一致
- `GET /api/proxy/coordinate?step=<id>&token=<run>&flaky=<0..5>&forceFail=1&delayMs=<ms>`
  → 成功 `200 {ok:true, packet:{step,verdict,...}, proxy:{attempts,retried,attemptLog[]}}`；
  重试耗尽 `502 {ok:false,error:"proxy_retries_exhausted",proxy:{...}}`
- `GET /api/proxy/packet?label=<id>&delayMs=<ms>` → 迟到回包探针（始终成功，用于关闭门演练）

本机上游故障语义：`flaky=N` 让同一 `faultKey`（默认 `token|step`）的前 N 次
上游请求返回 503；`forceFail=1` 让该步骤恒返回 500；代理只重试
`429/5xx/网络错误`，退避 `60ms * attempt`，上下文取消立即停止。

## 页面驱动 / 检视钩子

浏览器控制台或测试中可使用：

```js
window.__gestureApp.getOrder()                 // 当前稳定身份顺序
window.__gestureApp.resetStage()               // 恢复顺序、滚动、拖拽样式
window.__gestureApp.coordinator.getDebugState() // 区域、活动会话、仲裁轨迹、路由计数
window.__gestureApp.lab.gate.snapshot()        // {runId,closed,reason,accepted,ignored}
window.__gestureApp.runScenario({ flaky: 2 })  // 编程式启动协调计划
window.__gestureApp.lab.close('test')          // 关闭协调器（后续回包被忽略）
window.__gestureApp.sendLatePacket()           // 发送迟到回包探针
```

界面右侧“指针手势冲突协调台”可直接选择故障次数、勾选“方向仲裁永久失败”、
调整延迟、开始/关闭/重置，并查看每步状态、代理尝试明细与带时间戳的日志；
舞台底部的协商条实时显示候选链、主导轴、胜者与判定依据，路由芯片显示
每个区域收到的移动事件数。

## 设计说明

- 手势滚动由协调器 1:1 驱动 `scrollLeft/scrollTop`（表面设置
  `touch-action:none`），因此阈值、方向与接管完全可观测、可测试；
  滚轮与键盘滚动走原生/`scrollBy`，互不冲突。
- 拖拽采用“占位符 + 固定跟随”：启动时快照稳定顺序与条目矩形，拖拽中按
  指针中点重算插入位并移动占位符；提交时把条目插入占位符位置，取消时
  按快照顺序 `appendChild` 还原。
- 前端内核（`kernel.js`）为无 DOM 纯 ESM，浏览器与 `node:test` 共用同一份
  仲裁/代际门实现；Go 侧契约测试与 Playwright 端到端共同保证前后端常量
  （8px / 420ms / 10px / 3 次尝试）一致。

Repository initialized for 20261205.
