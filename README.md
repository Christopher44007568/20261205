# CSS 媒体特性查询构建器

面向响应式布局与用户偏好设置的可视化媒体特性查询构建器。支持组合方向、对比度、
强制配色、减少动效、指针/悬停类型与宽度条件，实时展示当前环境命中的组件版本。

## 运行

```bash
go run .                       # 默认监听 :8080
ADDR=:18399 go run .           # 自定义端口
```

打开 `http://localhost:<端口>/`。前端为原生 ES Module，由 Go 通过 `go:embed` 托管，
无外部构建步骤。

## 测试

```bash
go test ./...                  # 解析器与 HTTP 处理器单元/集成测试
node --test test/match.test.mjs    # 前端匹配引擎单元测试
node test/browser-smoke.mjs http://127.0.0.1:18399   # 真实浏览器冒烟测试（需 CDP 浏览器）
```

## 需求落点

- 五类条件组合：`web/js/core/match.js` 定义 `orientation`、`prefers-contrast`、
  `forced-colors`、`prefers-reduced-motion`、`pointer/any-pointer`、`hover` 与宽度特性。
- 实时命中组件版本：`web/js/ui/matrix.js` 用 `evaluateQuery` 对每个变体求值，
  区分 命中 / 未命中 / 回退 三种视觉状态。
- 取样例三态区分：`internal/api/server.go` 中 200 成功、404 `not_found`（无记录）、
  502 `upstream_failure`（接口失败）。演示编号：`BIZ-1001/1002` 有数据、
  `BIZ-9001` 无记录、`BIZ-ERR-*` 触发接口失败。
- 条件冲突提示：前后端均实现冲突分析（`findConflicts` / `Group.Conflicts`），
  枚举特性取值互斥或 `min-width > max-width` 时给出原因；矩阵中始终展示“实际命中组合”。
- 模拟后重算：`web/js/ui/simulation.js` 修改模拟状态即触发订阅重渲染，
  方向或指针模拟变化后组件版本立即重算。
- 不支持特性回退：`web/js/core/env.js` 用 `matchMedia` 探测特性支持，
  不支持时在条件行与矩阵中标出“回退”，求值时跳过该条件。
- 重复条件不产生两个视觉状态：构建器与后端均做归一化去重
  （`dedupeConditions` / `Group.Normalize`），重复条件在保存校验阶段直接报错。
- 保存前语法校验：前端调用 `POST /api/queries/validate`，确认接口
  `POST /api/selections` 在服务端再次校验语法，非法查询返回 400。
- 双视图同步：构建器视图与版本矩阵视图共享同一份条件状态（`web/js/core/state.js`）。
- 旧响应转入历史：新修订替换当前样例时，旧样例进入本地历史；服务端保留全部修订，
  可通过 `GET /api/samples/history` 查看。
- 已确认选择不可反向改写：确认后的选择按组件锁定，矩阵反向同步只改构建条件，
  重复确认返回 409 `selection_locked`，需显式 `DELETE` 解锁。

## API 一览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/samples?bizId=` | 取最新样例（区分无记录/接口失败） |
| GET | `/api/samples/history?bizId=` | 修订历史 |
| POST | `/api/samples/revision` | 发布新修订 |
| POST | `/api/queries/validate` | 保存前查询语法校验 |
| GET | `/api/selections?bizId=` | 已确认选择列表 |
| POST | `/api/selections` | 确认并锁定选择 |
| DELETE | `/api/selections/{bizId}/{componentId}` | 解锁 |
