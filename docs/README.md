# 长时间阅读页面的唤醒锁控制器

一个自包含的全栈示例：Go 提供数据服务，原生 ES Module 前端实现 Screen Wake Lock
控制器、阅读计时/提醒、面板数据服务客户端与批量记录处理。

## 运行

```bash
go run ./cmd/wakelock-server          # 默认监听 :8080
ADDR=127.0.0.1:9000 go run ./cmd/wakelock-server
```

浏览器打开 `http://localhost:8080/`（Screen Wake Lock 要求安全上下文，
本地 `localhost` 与 https 可用；非安全上下文会得到 `SecurityError` 并显示失败原因）。

## 测试

```bash
go test ./...                         # Go 服务：批量矛盾、失败响应、请求取消
cd web && node --test 'test/**/*.test.js'   # 前端：状态机、计时、面板客户端、批量校验
```

## 需求与实现对照

| 需求 | 实现位置 |
| --- | --- |
| 开始专注阅读时申请屏幕常亮 | `web/js/wakeLockController.js` `start()`/`acquire()`，按钮见 `web/index.html` |
| 暂停、离开页面、标签页隐藏时释放 | `pause()`、`handlePageHide()`、`handleVisibility()`（监听 `pagehide`/`visibilitychange`） |
| Go 面板服务提供失败响应，且可独立取消 | `GET /api/panel?fail=1[&delay=…]`（`internal/server/server.go`），前端 `PanelClient` 每个请求独立 `AbortController` |
| 失败解释原因并降级为带提醒的计时阅读，绝不显示为已启用 | 失败只进入 `failed` 状态并渲染原因（`describeWakeLockError`）；`ReadingTimer` + `ReminderService` 继续运行 |
| 暂停后重新进入不自动续锁 | `autoRelock` 始终为 false，回到前台不触发 `request()`，需点「手动重新申请」 |
| 重复申请只保留一个有效句柄 | `acquire()` 先 `releaseHandle()`，并用 `requestSeq` 使过期请求失效 |
| 失去权限/被系统收回立即转失败并说明 | sentinel `release` 事件 → `failed`，原因说明被浏览器/系统收回 |
| 批量矛盾输入不得静默合并 | 服务端 `Validate`/`ApplyBatch` 整批 409 拒绝且不写入；前端 `validateBatch` 同步预检 |
| 恢复旧版界面后旧响应不能再改变界面 | `PanelClient.beginGeneration()` 世代令牌，旧世代响应被丢弃并计入「忽略的过期响应」 |

## HTTP 接口

- `GET /api/panel`：面板策略数据；`fail=1` 返回 503 可解释错误；`delay=2s` 配合 `fail` 模拟慢失败，便于验证取消（请求上下文取消后不写任何响应）。
- `POST /api/batch`：请求体 `{"records":[{id, action, duration?, note?}]}`，`action` 为 `acquire|release|pause`。同一 `id` 在一批内出现互斥动作返回 409，且不写入任何记录；完全相同的重复项允许提交并在 `duplicates` 中计数。
- `GET /api/records`：列出已写入记录。

## 目录

```
cmd/wakelock-server/main.go   入口，静态资源通过 go:embed 打包
internal/server/              路由、面板服务、批量存储与 Go 测试
web/index.html                阅读页与控制面板
web/js/                       唤醒锁状态机、计时提醒、面板客户端、批量校验、DOM 装配
web/test/                     node:test 前端单元测试
```
