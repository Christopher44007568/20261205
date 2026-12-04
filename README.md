# 20261205

Repository initialized for 20261205.

## 滚动锁定协调器

多层弹窗/抽屉同时打开时的页面滚动锁定协调示例，Go 本地服务 + 原生前端。

```bash
go run .          # 默认监听 :8081，可用 PORT 环境变量覆盖
go test ./...     # 运行单元测试
```

- `main.go`：受控样例 API（`/api/coordinator/sample|bump|confirm`、`/api/drafts`），协调器只读草稿、不修改。
- `static/app.js`：滚动锁定协调器（引用计数 + 滚动条宽度一次性补偿）、层栈 Esc 关闭最上层、版本切换释放上轮资源、筛选隔离待确认内容。
