# 20261205

多语言内容对照器（Multi-language Content Comparator）

按资源键语义对齐 3–5 种语言，高亮变量、术语与长度差异，支持 RTL 语言独立排版；
后端为字段结构稳定的 Go 响应服务，支持本地重试、检查点恢复、双入口并发与全程溯源。

## 运行

```bash
go test ./...
go run ./cmd/server            # 默认 :8080，可用 ADDR=:9090 覆盖
# 浏览器打开 http://localhost:8080/
```

## 目录结构

- `internal/compare`：纯函数对照引擎。map 输入天然无序，按资源键并集排序对齐，
  与各语言资源键的顺序无关；输出变量/术语/长度/缺键差异和高亮 span。
- `internal/session`：并发安全的会话状态，含版本号、检查点、失败分支、RTL 方向
  与逐差异溯源（`compare` / `patch` / `restore`）。
- `internal/api`：版本化 HTTP 信封（`schemaVersion`、`source`、`version`、
  `entryId`、`failedBranches`），字段结构固定，客户端可本地重试。
- `cmd/server`：服务入口，同时托管 `web/` 静态页面。
- `web/`：原生 HTML/CSS/JS 前端，无构建步骤。

## 需求对照

- 键顺序不同仍对齐：引擎对资源键并集排序，按 map 语义连接（见 `internal/compare/engine.go`）。
- 高亮变量/术语/长度：`{{x}}`、`${x}`、`{x}`、`%s`/`%1$d` 归一化比对；
  术语走术语表；长度偏差超阈值（默认 30%）告警。
- RTL 独立排版：`POST /directions` 按语言单独保存方向，与语言固有 RTL 解耦。
- 切换基准语言：`POST /base` 立即重算全部变量、术语、长度统计，前端同步重排。
- 隐藏不完整语言：`POST /hidden` 只改可见性，不删除任何 bundle、行或差异结果。
- 修复一处差异：`POST /keys` 仅改一个键+语言，溯源只标记该坐标，其余保持 `compare`。
- 检查点恢复：`POST /checkpoints` 快照不可变；`POST /restore` 恢复后每个差异仍带
  来源条目、资源键、语言与 `restore` 标记，可回溯到每个差异源。
- 双入口并发：请求头 `X-Entry-Source: entry-a|entry-b` 区分来源；响应信封附
  `source`、`version`、`entryId`，失败分支带条目、来源、语言与原因；`-race` 通过。
- 本地重试：`POST /retry` 重放上一次对照请求，生成新条目 ID 并保留来源。

## 主要接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/sessions` | 创建会话并执行首次对照 |
| POST | `/api/sessions/{id}/base` | 切换基准语言并重算 |
| POST | `/api/sessions/{id}/keys` | 定点修复单个资源键 |
| POST | `/api/sessions/{id}/hidden` | 隐藏/恢复语言（不删数据） |
| POST | `/api/sessions/{id}/directions` | 独立保存 RTL 预览方向 |
| POST | `/api/sessions/{id}/checkpoints` | 保存检查点 |
| POST | `/api/sessions/{id}/restore` | 恢复检查点并保留溯源 |
| POST | `/api/sessions/{id}/retry` | 本地重试上次请求 |
| GET  | `/api/sessions/{id}` | 状态、失败分支、来源历史 |
