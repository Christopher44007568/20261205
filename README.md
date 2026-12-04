# 20261205

## 翻译占位符语义检查器

比较源文与译文中的变量、富文本标签和标点占位符，识别缺失、重复、顺序变化与跨标签嵌套错误。
后端为 Go 编写的本地 HTTP 服务，内置异常流程备选数据，便于重复测试。

### 检查规则

- **变量**：支持 `${name}`、`{{name}}`、`{name}`、`%s`/`%1$d`、`$name`、`@name`。
  仅比较同名变量的出现次数，区分「缺失」与「重复/新增」两类问题，分别定位。
- **富文本标签**：基于栈结构校验开闭配对与嵌套层级，精确定位跨标签嵌套、
  孤立闭合标签、未闭合标签，并给出关联开标签的行列位置；再比较源文与译文的标签结构。
- **标点占位符**：覆盖省略号（`…`/`...`）、破折号（`—`/`–`）与 HTML 实体
  （`&hellip;`、`&mdash;`、`&nbsp;` 等），按类型比较出现次数。
- **合法语序调整**：变量集合一致但顺序变化、标签整体换位且层级完整时，只输出
  `orderChanges` 提示，不计入问题，不会误报。
- 所有问题均带字节偏移、行列号与上下文预览；问题按变量 / 标签 / 标点分类计数。

### 关键语义

- 修复一处后重新检查，剩余问题数量、分类计数与占位符预览同步更新。
- 切换源文版本会重新扫描并重新映射占位符 ID（`v1/t1/p1` 按类内出现顺序重新分配）。
- 导出译文只返回译者当前输入的原文，**不会自动补齐**缺失的变量或标签。
- 会话采用版本号 CAS：携带过期 `baseRevision` 的请求返回 `409 stale_revision`，
  旧结果不能覆盖新状态；前端配合 `AbortController` 取消在途请求。
- 会话结束（`ended=true`）后，检查、版本切换等一切写操作返回
  `409 session_ended`，已结束的请求不能重新写入状态；导出等只读操作仍可用。

### 快速开始

```bash
go run ./cmd/server -addr :8080 -web web
# 打开 http://127.0.0.1:8080
go test ./...          # 单元与 HTTP 层测试
go test -race ./...    # 并发竞态检测
```

### HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/fixtures` | 列出异常流程备选数据 |
| GET | `/api/fixtures/{id}` | 查询单条备选数据（含多版本源文） |
| POST | `/api/sessions` | 创建会话并执行首次检查 |
| GET | `/api/sessions/{id}` | 查询会话状态与最近一次报告 |
| POST | `/api/sessions/{id}/check` | 语义检查（body 含 `baseRevision`） |
| POST | `/api/sessions/{id}/version` | 切换源文版本并重新映射占位符 |
| POST | `/api/sessions/{id}/end` | 结束会话，之后写操作一律拒绝 |
| GET | `/api/sessions/{id}/export` | 导出译文原文（不补齐占位符） |

### 目录结构

```
cmd/server/          服务入口，托管 API 与前端静态文件
internal/placeholder 占位符分词、标签栈校验与语义比较
internal/server      会话状态、并发控制、异常流程模拟与 HTTP 路由
web/                 原生 HTML/CSS/JS 前端，无构建步骤
```

### 内置备选数据

- `mixed-errors`：变量缺失 + 跨标签嵌套，含两个源文版本
- `legal-reorder`：合法语序调整，验证不误报
- `duplicate-vars`：变量重复与源文不存在的新增变量
- `punctuation`：标点占位符缺失与重复，含两个源文版本
- `server-error` / `server-timeout` / `empty-payload`：500、超时、空响应异常流程
