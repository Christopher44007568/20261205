# 条件表单规则模拟器

一个由**本地规则**驱动的多步骤表单模拟器。用户修改字段值即可实时观察字段
显隐、必填、校验与步骤跳转如何变化；规则循环、互相矛盾的必填条件、永久不可达
字段在模拟开始前被静态检测，循环或矛盾会**阻断模拟**。

## 核心设计

### 1. 统一字段依赖图

显隐（`visible`）、必填（`required`）、校验（`validate`）与步骤跳转（`jump`）
全部注册到同一张依赖图（`internal/form/graph.go`）：

- 字段节点 `field:<id>`、步骤节点 `step:<id>`、跳转伪节点 `jump:<stepId>`。
- 每条边携带规则 id 与规则类型，UI 直接渲染该图。
- 表达式依赖提取 `Refs` 同时服务于建图、SAT 检查与增量重算。
- 默认步骤连线仅用于导航展示，不参与“规则循环”判定（允许跳转回退）。

### 2. 静态检测（`internal/form/analysis.go`、`sat.go`）

- **规则循环**：对依赖图做 DFS 三色标记，发现环即输出 `rule_cycle` 并阻断。
- **矛盾必填/显隐**：基于有限域枚举的可满足性检查器，识别
  - 相同结果却挂在互斥条件下（结果永远无法生效）；
  - 同一赋值同时满足相反结果的两条规则。
  命中 `contradictory_rules` 即阻断；枚举超出上限（默认 10 万组）时返回
  `unknown`，绝不误报。
- **永久不可达**：从入口步骤沿默认边与跳转边求 BFS 闭包，标记不可达步骤；
  对字段判定“始终被隐藏”或“所在步骤不可达”，进入不可达清单（告警，不阻断）。
- 条件恒假的规则报告 `dead_rule` 告警。

### 3. 增量重算（`internal/form/engine.go`）

- 字段变化时沿依赖图 BFS 求闭包，只重算受影响字段与步骤，其余状态原样保留；
  响应中的 `recomputed` 字段即本次实际重算集合。
- 当前值下隐藏的字段或不可达步骤进入**运行时不可达清单** `unreachableNow`。
- 每次修改（含恢复原值）都向 `history` 追加一条记录，恢复**不截断**变化路径；
  专注位置 `focusFieldId` 始终跟随最近编辑字段并在快照中保留。

### 4. 关闭/重进与过期回调（`internal/form/session.go`、`store.go`）

- 关闭时把完整快照（值、历史、专注位置、当前步骤、纪元 epoch）落盘；
  重新进入时载入快照并把 epoch +1。
- 回调只在 epoch 与当前开放纪元一致时生效；过期回调按策略
  `audit`（留痕后丢弃）或 `discard`（直接丢弃）处理，**绝不修改引擎状态**。

### 5. 源对象删除即最终结果

删除表单定义会移除文件并追加持久化墓碑（`tombstones.json`）。此后任何读取都
返回 404，相同 id 不允许被重新创建——用户再次看到的就是已保存的删除结果。

### 6. 有序测试端点

`POST /api/test-runs` 接收批量请求，在互斥锁内**严格按数组次序**执行，
每个响应保留 `seq`、`receivedAt`、`startedAt` 与 `elapsedMs`（含可选 `delayMs`）。
HTTP 处理器与测试端点共用同一个 `App.Dispatch`，行为完全一致。

## 运行

```bash
go test ./...                       # 全部单元/HTTP 测试
go run ./cmd/server -addr :8080 \
  -data ./data -stale-policy audit  # audit 留痕 | discard 直接丢弃
# 浏览器打开 http://localhost:8080
```

内置四个演示表单：正常多步骤表单、循环规则（阻断）、矛盾必填（阻断）、
不可达字段（告警）。前端可直接编辑字段、查看依赖图、不可达清单、历史路径、
演练过期回调并触发有序批量测试。

## HTTP API

- `GET  /api/forms` / `POST /api/forms` / `GET /api/forms/{id}` / `DELETE /api/forms/{id}`
- `GET  /api/forms/{id}/analysis` — 静态分析（循环/矛盾/不可达/依赖边）
- `GET  /api/tombstones` — 已持久化的删除记录
- `POST /api/sessions/{id}/open` / `close` / `view`
- `POST /api/sessions/{id}/fields/{field}/value` — 修改字段（增量重算）
- `POST /api/sessions/{id}/fields/{field}/restore` — 恢复原值（保留历史/专注）
- `POST /api/sessions/{id}/focus` / `steps/{step}`
- `POST /api/sessions/{id}/callbacks` / `GET /api/sessions/{id}/audits`
- `POST /api/test-runs` — 有序批量测试，保留响应时间

## 目录结构

```
cmd/server/            服务器入口与演示数据播种
internal/form/
  model.go             表单/步骤/字段/规则/表达式 AST 模型
  expr.go              表达式求值与依赖提取
  graph.go             统一依赖图、引用校验、循环检测
  sat.go               有限域可满足性检查器
  analysis.go          矛盾规则与永久不可达检测
  engine.go            模拟引擎、增量闭包、快照、历史
  engine_eval.go       显隐/必填/校验/跳转求值与运行时清单
  session.go           会话纪元、关闭重进、过期回调策略
  store.go             文件存储、墓碑（删除持久化）
  testrun.go           有序测试批量执行与响应计时
  app.go, http.go      服务门面与 HTTP 路由
  demo.go              内置演示表单
  webassets/           嵌入式前端单页应用
```
