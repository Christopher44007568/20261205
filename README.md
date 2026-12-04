# 历史快照差异器（History Snapshot Differ）

浏览器历史条目状态比较器：把页面状态（路由、查询参数、本地筛选、组件展开、本地业务数据）
序列化为带版本和校验和的快照，支持多标签页并排核对、版本迁移、损坏隔离与安全的部分恢复。
所有快照只保存在浏览器 `localStorage`，不上传任何数据。

## 目录结构

```
simulator/            Go 数据模拟器（HTTP 服务 + 本地 JSONL 来源账本）
  main.go             启动入口，静态托管 web/ 与 API 路由
  server.go           失败计数 / 本地重试判定 / 来源查询 / 重置
  store.go            请求来源的磁盘持久化（追加写 JSONL）
  server_test.go      重试、来源标注、账本持久化等单元测试
web/
  index.html          演示页面
  css/styles.css      样式
  js/
    codec.js          版本化序列化、v1/v2→v3 迁移、SHA-256 校验、严格校验
    diff.js           路由/查询/筛选/展开/本地数据五段式差异引擎
    restore.js        部分恢复计划与“只补不盖”合并、版本不回退
    storage.js        localStorage 仓库与损坏快照隔离
    simulator-client.js  带来源标注的请求客户端与本地有界重试
    app-state.js      演示应用的实时状态（五个可独立恢复的区段）
    samples.js        v1/v2 旧版样例、被篡改与截断损坏样例
    app.js            主应用接线
    ui/               快照列表、差异视图、恢复面板、实时面板、模拟器面板
test/                 Node 原生测试（23 个逻辑测试 + 5 个 jsdom DOM 测试）
```

## 运行

```bash
# 启动 Go 模拟器并同时托管浏览器应用（默认 :8080）
go run ./simulator -addr :8080 -web web
# 打开 http://localhost:8080/

# 仅运行测试
go test ./...
npm test

# DOM 级测试需要环境中存在 jsdom（通过 NODE_PATH 提供即可）
NODE_PATH=/path/to/node_modules node --test test/browser-dom.test.js
```

## 序列化与版本迁移

快照信封在所有版本中保持同一外层结构：

```json
{ "format": "history-snapshot", "version": 3, "checksum": "<sha256>", "payload": { "state": {}, "meta": {} } }
```

- 校验和针对 `payload` 的规范 JSON（递归排序键）计算，任何篡改或截断都会触发 `checksum-mismatch`。
- `v1`（`collapsedIds` 数组 + `data`）→ `v2`（`expanded` 布尔映射 + `data`）→ `v3`（`expanded` 字符串数组 +
  `localData` + `dataVersion`），迁移在通过完整性校验之后进行。
- 结构非法（如路由不以 `/` 开头、`dataVersion` 非非负整数）同样抛出 `CorruptSnapshotError`。

## 损坏状态不可恢复

`SnapshotRepository.importRaw` 与每次列表刷新都会重新解析全部条目：

- 有效条目附带 `parsed` 状态，可比较、可恢复。
- 损坏条目被标记 `corrupt` 并显示“损坏 · 不可恢复”徽标，不提供 A/B 选择或恢复按钮，仅可删除。
- 损坏条目永远不会被反序列化回一个看似有效的页面状态。

## 五段式差异

`diff.js` 对两个快照分别计算并在 UI 并排展示：

- **路由**：路径整体变更。
- **查询参数 / 本地筛选**：逐 key 归类为新增（`+`）、删除（`−`）、修改（`≠`），数组值按结构比较。
- **组件展开**：以集合差异表示展开组件的加入与移除。
- **本地业务数据**：key 级增删改与 `dataVersion` 方向（B 更新 / B 更旧）分开呈现。

## 部分恢复与防覆盖

恢复流程强制“先看计划、再确认应用”：

1. 在恢复面板勾选要恢复的区段（路由、查询、筛选、展开、本地数据可任意组合）。
2. `planRestore` 生成具体计划与警告，UI 展示后“确认恢复”按钮才会启用。
3. `localData` 使用只补不盖（fill-only）合并：快照中缺失于当前页面的 key 被补回；
   当前已存在的 key 视为快照之后产生的业务数据，一律保留。
4. `dataVersion` 只升不降：快照版本更旧时仅补数据且版本号不回退，并显示醒目警告。

## 多标签页来源标注

- 每个标签页首次加载时生成 `tab-xxxx` 标识并存入 localStorage；快照 `meta` 记录 `origin` 与 `tabId`。
- 快照列表与并排差异卡片均显示来源和标签页，方便区分同一浏览器内多个标签页的历史副本。
- 快照可导出为 JSON 文件，在另一个标签页/窗口导入后并排核对。

## Go 数据模拟器

`simulator/` 是一个无外部依赖的 Go HTTP 服务：

- `GET /api/simulate?origin=...&tabId=...&attempt=N&failUntil=K`：当 `attempt < failUntil` 时返回
  503 且 `retryable: true`，达到阈值后返回 200，模拟可在本地重试的瞬时故障。
- 每次尝试（含失败）都追加记录到本地 `data/request-sources.jsonl`，字段包含来源、标签页、尝试次数、
  HTTP 状态和结果；进程重启后账本继续保留。
- `GET /api/requests?origin=...` 按来源查询账本，`POST /api/requests/reset` 清空账本。
- 浏览器端 `SimulatorClient` 自动携带 `X-Request-Origin` / `X-Tab-Id`，采用指数退避的有界重试，
  并在 localStorage 保存一份本地尝试镜像。

## 测试覆盖

- Go：失败后重试成功、按来源过滤、账本重启持久化、重置（`go test ./...`）。
- Node：序列化往返、v1/v2 迁移、校验和/JSON/结构三类损坏拒绝、五段差异、部分恢复与版本不回退、
  仓库隔离与容错（`npm test`）。
- jsdom：真实 DOM 下的面板渲染、来源标注、损坏条目不可选择、恢复计划与应用、旧版迁移。
- 另用 headless Chromium + CDP 完成端到端冒烟：捕获 → 篡改隔离 → v1→v3 迁移 → 并排差异 →
  部分恢复，以及模拟器 503/503/200 的本地重试与双端来源记录。
