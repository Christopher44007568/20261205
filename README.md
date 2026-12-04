# 20261205

Repository initialized for 20261205.

## 键盘演示动作编排器

面向键盘用户的页面操作录制/回放器，配套 Go 版本化测试端点。

- 运行：`go run .`，访问 http://localhost:18231/
- 测试：`go test ./...`

### 端点

- `GET /api/orchestrator/actions?version=vN` 按版本返回键盘演示动作（响应头带 `X-Action-Version` / `X-Action-Checkpoint`）
- `GET /api/orchestrator/versions` 列出版本
- `POST /api/orchestrator/sync` 同步两个视图；双方相对基线都有改动时返回 409 及双方版本，不悄悄选一个
- `POST /api/orchestrator/import` 导入旧数据；旧检查点与当前版本冲突时返回 409 先核对，`?force=true` 确认后导入

### 前端（web/）

- `recorder.js` 录制 focus / input / shortcut / popup 四类动作；回放前核对目标版本，元素消失时暂停并重新绑定（只改该步骤），危险提交每次回放需再次确认，取消回放清理全部监听与临时状态
- `demo.js` / `index.html` 演示页面
