# 20261205

Repository initialized for 20261205.

## 浏览器内演示控制器

一套纯浏览器端的演示控制器，外加 Go 提供的接口桩（离线 / 超时 / 成功三态）。

### 运行与测试

```bash
go run .                      # 默认 :8080，端口占用时用 PORT=xxxx go run .
go test ./...                 # Go 接口桩测试
npm test                      # 前端纯逻辑测试（node --test，共 21 个）
```

打开 `http://localhost:<port>/` 即可使用。前端为原生 ES Module，无构建步骤。

### 需求与实现映射

- 进入 / 退出全屏：`web/js/fullscreen.js` 封装标准与 webkit 前缀 API。
- 三种退出来源同步：按钮退出、系统 Esc、权限变化都会触发 `fullscreenchange`，
  该事件是界面状态的唯一事实来源（`syncFullscreenUI`），按钮文案、
  `aria-pressed`、本地意图与会话文档在同一个回调里更新。
- 拒绝授权：`requestFullscreen` 的 rejection 被归一成 `PERMISSION_DENIED`，
  结果区标记请求步骤失败，但不刷新页面、不接管焦点；键盘导航与演讲提示在普通模式继续可用。
- 演讲提示：`N` 键或按钮切换，普通模式与全屏模式都可用，状态独立持久化。
- 键盘导航：方向键 / 空格 / PageUp·Down 翻页，Home / End 跳首尾，
  `F` 全屏、`N` 提示、`T` 计时；监听挂在 `document` 上，全屏与否都生效。
- 暂停计时：`web/js/timer.js` 纯逻辑，暂停冻结累计毫秒，恢复后继续；
  计时器与全屏意图在 `localStorage` 和会话接口里都是独立字段，互不覆盖。
- 恢复上次页：`web/js/navigation.js` 的保护守卫记录“用户是否已手动选页”，
  启动时自动恢复仅在未手动导航时生效；之后手动选择的新页面不会被恢复动作覆盖。
- 结果区不混合成败：`web/js/run-state.js` 把全屏演示拆成三个独立步骤
  （能力检查 → 请求全屏 → 接口同步），每步独立记录成功 / 失败 / 错误详情；
  整体仅在全部成功时为“成功”。重试只重跑失败（含未完成）步骤，成功步骤原样保留。

### Go 接口桩

| 接口 | 方法 | 说明 |
| --- | --- | --- |
| `/api/stub/mode` | GET / PUT | 读取或切换 `success` / `offline` / `timeout` |
| `/api/session` | GET / PUT | 会话文档（页码、提示、计时、全屏字段独立） |
| `/api/health` | GET | 始终可用，用于区分“网络断开”和“桩切离线” |

所有响应使用统一信封 `{ ok, mode, data?, error?, metadata }`，
`metadata` 始终包含 `serverTime`、`requestId`、`mode`、`latencyMs`、`path`，
离线返回 503 + `OFFLINE`，超时返回 504 + `TIMEOUT`。前端客户端
（`web/js/api.js`）另带 4 秒 `AbortController` 超时，错误归一化为
`CLIENT_TIMEOUT` / `NETWORK_OFFLINE` / 桩错误码，并保留元数据。

### 目录结构

```
main.go / server.go / session.go   Go 服务与接口桩（web 目录通过 embed 打包）
server_test.go                     接口桩三态、元数据、字段独立性测试
web/index.html, web/styles.css     演示界面
web/js/                            全屏、计时、导航守卫、步骤状态机、API 客户端
test/                              Node 内置测试运行器的前端单元测试
```
