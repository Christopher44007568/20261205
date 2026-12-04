# 活动卡片分享流程

本地生成的活动卡片分享方案：前端先让用户选择标题、摘要和可选链接，再调用
Web Share API；浏览器不支持或用户取消时，提供复制摘要与下载纯文本的替代方案。
Go 接口桩实现“分享载荷构造器”，以延迟响应和明确状态驱动整个流程。

## 运行

```bash
go run .              # 默认 :8080，可用 ADDR=:18081 覆盖
go test ./...         # 后端单元测试
node --test web/share-core.test.js   # 前端纯函数测试
```

打开 `http://localhost:8080/`，点击“分享这张卡片”。

## 目录

- `main.go`：HTTP 入口，`go:embed` 托管 `web/` 静态资源。
- `internal/share/types.go`：任务、检查点、历史事件与状态常量。
- `internal/share/store.go`：线程安全内存存储、幂等键、乐观并发、检查点回退。
- `internal/share/constructor.go`：延迟构造器与统一纯文本组合规则。
- `internal/share/handler.go`：REST 接口与明确错误码（400/404/409/405/503）。
- `web/index.html`、`web/styles.css`：分享对话框与构造器面板。
- `web/share-core.js`：纯文本组合、能力检测、取消识别、幂等键（可独立测试）。
- `web/app.js`：页面控制器，串联草稿、构造、分享、回退与历史。

## 接口

| 方法与路径 | 说明 |
| --- | --- |
| `POST /api/share-tasks` | 创建任务，`idempotencyKey` 命中时复用同一任务 |
| `GET /api/share-tasks/{id}` | 查看任务与明确状态 |
| `PATCH /api/share-tasks/{id}` | 分字段更新，带 `version` 乐观锁 |
| `POST /api/share-tasks/{id}/construct` | 延迟构造，期间 `construct`，完成 `ready` |
| `POST /api/share-tasks/{id}/checkpoints` | 保存不可变检查点 |
| `GET /api/share-tasks/{id}/checkpoints` | 查看检查点 |
| `POST /api/share-tasks/{id}/rollback` | 回退到旧检查点并整体恢复临时稿 |
| `GET /api/share-tasks/{id}/history` | 历史仅查看（只读，无修改入口） |

状态机：`draft → construct → ready → shared`，旁路 `cancelled`、
`unsupported`、`failed`，所有状态都以字符串显式返回。

## 需求对照

- 先选择标题、摘要、可选链接，再调用 Web Share API：见 `web/app.js` 的
  `constructAndShare`，分享数据按 `title`、`text`（摘要）、`url`（链接）区分。
- 不支持分享或用户取消时提供复制与下载：`isWebShareSupported` 检测能力，
  `isShareAbortError` 识别取消；两个替代按钮共用 `composePlainText`，
  复制内容与下载文件内容完全一致。
- 延迟响应与明确状态：`Constructor.Construct` 等待 `ConstructDelay`，
  延迟期间任务为 `construct`，可通过 `GET` 轮询，完成后返回 `ready` 与载荷。
- 取消系统分享不清空草稿：取消只把任务置为 `cancelled`，表单与
  `localStorage` 草稿保留，可继续编辑。
- 重复点击不创建两个任务：前端 `state.constructing` 护栏加后端
  `idempotencyKey` 幂等，重复请求返回同一任务（`reused: true`）。
- 返回页面焦点落到原触发按钮：`dialog` 的 `close` 事件对记录的触发按钮
  调用 `focus()`。
- 回退旧检查点时临时稿跟随恢复：`Store.Rollback` 用检查点整体覆盖
  标题、摘要、链接与状态，前端同步回填表单。
- 两处同时改动时历史仅查看、当前操作可继续：`PATCH` 用版本号乐观锁，
  旧版本写入得到 409，当前草稿不被覆盖，刷新到最新版本后仍可继续；
  历史接口只有 `GET`，修改请求返回 405。
