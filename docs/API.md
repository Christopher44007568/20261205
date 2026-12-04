# 本地化数字输入解析器

把带地区分组符、小数符、百分号、正负号差异的用户输入，解析为统一的精确内部数值
（基于 `math/big` 的十进制，无浮点误差），并返回可展示给用户的解析依据。

## 分层结构

- `internal/number`：locale 规则、严格解析、精确十进制、往返格式化、多 locale 候选。
- `internal/task`：任务管理器，负责取消归档、代次（generation）防陈旧、确认保护、耗时记录。
- `internal/api`：按版本号区分的本地 HTTP API（v1 / v2）。
- `cmd/server`：本地服务入口。

## 内置 locale

| locale  | 分组符 | 小数符 | 分组模式 | 示例 |
| --- | --- | --- | --- | --- |
| `en-US` | `,` | `.` | 3-3-3 | `1,234,567.89` |
| `de-DE` | `.` | `,` | 3-3-3 | `1.234.567,89` |
| `fr-FR` | `\u202f`（兼容 `\u00a0`、空格） | `,` | 3-3-3 | `1\u202f234\u202f567,89` |
| `en-IN` | `,` | `.` | 3-2-2 | `12,34,567.89` |
| `de-CH` | `'` | `.` | 3-3-3 | `1'234'567.89` |

负号同时接受 ASCII `-` 与 Unicode 减号 `\u2212`。

## 严格解析规则（绝不自动猜测）

- 多个小数符 → `MULTIPLE_DECIMAL_SEPARATOR`（422），不猜测哪个是分组符。
- 同一输入混用不同分组符（如 fr-FR 下空格与窄不换行空格混用）→ `MIXED_GROUP_SEPARATOR`。
- 分组宽度不符合 locale 模式、分组符出现在小数部分、首尾或相邻 → `INVALID_GROUPING`。
- 符号只能位于开头；百分号只能位于结尾，且至多一个。
- 空输入（含纯空白）→ `EMPTY_INPUT`，与真实零值 `0` 明确区分：空输入 `ok=false, empty=true`，零值 `ok=true`。
- 未知字符、未知 locale 均有独立错误码。

## 往返一致性

解析得到的内部值用 locale 重新格式化后再次解析，必须映射回同一个内部值：

```
输入 → 精确 Decimal → Format(locale) → 再 Parse → 相等
```

格式化输出不含百分号（百分号只用于解析时除以 100），保证往返稳定。

## 切换 locale 与候选

`v2` 接口保留原始输入不变，并对所有已注册 locale 重新求值，返回 `candidates`：
同一段标点在不同 locale 下可能合法或非法，候选里带各自的结构化错误，便于 UI 展示。

## HTTP API

启动：`LOCALNUMBER_ADDR=127.0.0.1:8080 go run ./cmd/server`

- `POST /api/v1/parse`：基础信封（内部值、格式化、空标志、`elapsed_ms`）。
- `POST /api/v2/parse`：在 v1 基础上增加 `evidence`（token 证据）、`steps`（解析依据）、`candidates`。
- `GET  /api/locales`：列出 locale 规则。
- `POST /api/v2/tasks`：提交异步解析任务。
- `GET  /api/v2/tasks/{id}`：查询任务快照（含响应时间）。
- `POST /api/v2/tasks/{id}/confirm`：按 `generation` 确认结果。
- `POST /api/v2/tasks/{id}/cancel`：取消运行中任务并归档。

请求体：

```json
{ "input": "1.234.567,89", "locale": "de-DE" }
```

## 取消与陈旧请求保护

- 取消运行中任务：状态变为 `canceled` 并移入归档，迟到的工作结果被丢弃，无法再覆盖。
- 已完成/已确认任务不能再取消（返回 `TASK_FINISHED` / 409）。
- 每个任务带 `generation`；`confirm` / `complete` 校验代次，旧代次请求返回 409
  `STALE_REQUEST`，已确认结果永远不会被旧请求替换。
- 响应时间以 `elapsed_ms` 记录在结构化响应中。

## 测试

```
go test -race ./...
```

覆盖合法解析、全部错误码、往返稳定性、空/零区分、locale 切换候选、任务取消归档与
确认防陈旧。
