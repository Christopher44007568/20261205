# Locale 搜索匹配解释器

本地运行的 locale 搜索解释工作台。每条命中都会显示它由**重音折叠、大小写、
词序、前缀、别名**中的哪些因素造成，并按固定优先级标出主因。用户可以逐个
关闭因素立即重算，原始对象内容不会被改写。

Go 标准库提供纯函数匹配引擎、本地 HTTP API、可重试错误桩与后台合并演示；
浏览器端是零构建的原生 HTML/CSS/ES Modules，无外部网络请求。

## 运行

```bash
go run ./cmd/matcher -addr 127.0.0.1:8080 -web web
# 打开 http://127.0.0.1:8080/
```

也可以使用 `npm start`。默认端口被占用时通过 `-addr` 指定其他地址。

## 测试

```bash
go test ./...
npm test
bash scripts/smoke.sh
```

- Go 测试覆盖五因素识别、优先级、关闭后重算、确定性排序、源数据不变、
  错误桩契约和对象/条件合并。
- 前端状态测试覆盖刷新恢复、草稿隔离、合并不覆盖编辑内容。
- 冒烟脚本启动真实服务，检查静态页、API、503 重试、稳定 ID、排序与合并修订。

## 匹配与解释契约

**固定优先级**（多因素同时命中时）：

1. 重音折叠 `accent`
2. 大小写 `case`
3. 词序 `wordOrder`
4. 前缀 `prefix`
5. 别名 `alias`

每次搜索结果都返回五个因素各自的 `active`、`points` 和证据文本；前端同时在
结果卡与右侧解释面板展示全部五项，其中启用项高亮，未贡献项明确标为 `0`。

**关闭因素即重算**：请求携带当前五项开关，匹配引擎按开关重新归一化查询与
目标。关闭某个因素不会写回对象，也不会改变服务器中的原始 JSON。API 还会
返回每个因素的 `with / without / delta` 影响数，用于界面中的“关闭后 −N 条”
对比提示。

**确定性排序与稳定标识**：按相关度降序；同分时按对象稳定 ID 升序。结果携带
`stableKey = id` 和固定 `rank`，同一查询重复请求或刷新后顺序一致。

**刷新恢复**：查询、locale、五因素开关、当前解释对象、解释焦点、备注草稿和
合并记录都保存在版本化的 `localStorage` 键
`locale-match-explainer:v1` 中，重新加载后恢复并发起同一条件搜索。

**合并编辑保护**：草稿以 `locale + stable ID` 为键单独保存。后台对象/条件合并
只更新源对象版本并追加合并记录，不写入草稿键；当编辑框有焦点时，重新搜索也
不会重置其值或光标位置。合并日志会标记“编辑保留”。

## 错误桩与本地重试

顶部“接口桩错误”按钮会让 Go 返回可重试的 503：

```json
{
  "ok": false,
  "error": {
    "code": "stub_accent_interpreter_failure",
    "retryable": true,
    "candidate": {
      "name": "重音匹配解释器",
      "scenario": "accent_interpreter_partial_result",
      "retryLocally": true
    }
  }
}
```

失败响应不会返回半成品结果。前端保留上一次结果、查询、筛选和草稿，显示错误
横幅；“本地重试”使用当前持久化条件重新请求并清除错误。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康状态、对象数、修订 |
| `GET` | `/api/bootstrap` | locales、因素定义、优先级、示例、错误候选 |
| `POST` | `/api/search` | 查询 + locale + 五项开关，返回结果与解释 |
| `GET` | `/api/records?locale=` | 原始 locale 内容，用于检查不被过滤改写 |
| `POST` | `/api/merge` | 模拟 `object` 或 `condition` 后台合并 |
| `GET` | `/api/stub/error-candidates` | 错误场景候选 |
| `POST` | `/api/stub/fail` | 直接触发 503 错误桩 |

所有 API 使用统一信封：

```json
{
  "ok": true,
  "service": "Locale 搜索匹配解释器",
  "version": "1.3.0",
  "apiVersion": "v1",
  "data": {}
}
```

## 目录结构

```text
cmd/matcher/          服务入口
internal/search/      数据、Unicode 重音折叠、匹配模式、贡献计分、优先级与测试
internal/server/      HTTP 路由、错误信封、可重试错误桩、后台合并与接口测试
web/index.html        工作台页面
web/css/styles.css    响应式界面与因素视觉编码
web/js/api.js         本地 API 客户端（超时与结构化错误）
web/js/state.js       版本化持久化、草稿键与合并隔离
web/js/view.js        结果卡、五因素明细、解释面板和错误渲染
web/js/app.js         搜索编排、重试、合并和焦点保护
web/test/             Node 状态回归测试
scripts/smoke.sh      真实 HTTP 端到端冒烟
```

运行时只需要 Go 1.23+；前端测试需要 Node 20+；冒烟脚本另需 `curl` 与 Python 3。
无第三方 Go 依赖，也无前端运行时依赖。
