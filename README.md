# 可选树表格（Selectable Tree Table）

Go 本地服务 + 原生 Web 前端实现的树表格，支持父子级联选择、部分选择、
键盘横向/纵向导航、过滤焦点回退、批量撤销、节点删除时的例外清理、
本地暂存与并发提交保护，以及按调用先后排列的审计记录。

## 运行与测试

```bash
# 后端测试（领域模型 + HTTP 服务）
go test ./...

# 前端测试（导航器缓存：成功/失败都清理本次缓存）
npm test            # 等价于 node --test "web/tests/**/*.test.js"

# 启动本地服务（默认 :8080，端口占用时用 PORT）
PORT=18088 go run ./cmd/treetable
# 浏览器打开 http://localhost:18088
```

## 目录结构

```
cmd/treetable/main.go        入口、演示数据、静态资源托管
internal/treetbl/            领域逻辑（无 HTTP 依赖，可单测）
  tree.go / tree_mut.go      树索引、路径、最近可见祖先、挂载/拆卸
  selection.go               三态选择：显式/继承/显式取消/部分选中
  view.go                    过滤、展开、焦点、键盘导航
  store.go                   节点增删改、批量撤销点、版本号
  staging.go                 本地暂存（独立于已提交数据）与并发提交
  audit.go                   追加式调用审计
internal/service/            JSON HTTP API，所有调用（含失败）写审计
web/                         原生 HTML/CSS/JS，无构建步骤
  js/navigator-cache.js      单次操作暂存缓存，finally 语义清理
  js/api.js                  带 X-Request-Id 的 JSON 客户端
  js/app.js / keyboard.js / events.js  渲染、键盘、交互
  tests/                     Node 内置测试运行器的缓存测试
```

## 需求与实现对照

1. **父子级联与部分选择**：`selection.go` 只保存两类例外集合
   `Checked`（显式选中）与 `Excluded`（显式取消，用于抵消继承）。
   节点的有效状态取根到该节点路径上“最深的标记”；直接子节点选中态
   不一致时渲染为 `indeterminate`（部分选中）。
2. **显式 vs 继承**：行状态返回 `explicit / inherited / explicit-off /
   indeterminate / unchecked`，前端用不同颜色的状态徽标展示，
   `GET /api/nodes/{id}/state` 可核对折叠节点的有效状态。
3. **过滤后焦点落到最近可见祖先**：`View.SetFilter` 收集匹配节点及其
   全部祖先作为可见集，`Tree.NearestVisible` 自底向上返回路径上最深的
   可见节点；路径与可见集无交集时落到第一个可见行，无匹配时焦点为空，
   清除过滤后自动恢复。
4. **键盘横向纵向移动不改选择**：`View.Navigate` 只改焦点与展开态；
   ↑↓ 在可见行间移动，→ 展开/进入，← 折叠/回到父级，Home/End 跳首尾；
   测试 `TestNavigationNeverChangesSelection` 断言选择集合不变。
5. **批量撤销恢复原集合**：`Store.Batch` 先快照 `Checked/Excluded`，
   `UndoBatch` 用快照整体还原，撤销与后续操作互不混淆。
6. **删除/迁移节点清理只属于该节点的例外**：`Selection.Prune` 只删除
   子树内的标记，保留存活分支与祖先的标记；重挂父节点时同样处理。
7. **导航器缓存成功/失败都清理**：`runOperation` 在 `finally` 中删除
   本次操作的缓存条目，失败时先清理再抛错；前端测试覆盖成功、失败、
   并发互不清条目三种情况。
8. **Go 服务按调用先后返回记录**：审计只追加、序号从 1 递增，
   `GET /api/audit` 按到达顺序返回；失败调用（4xx/冲突）同样记录，
   并保存 `X-Request-Id` 供前后端核对。
9. **本地暂存不冒充最终提交**：暂存独立于已提交树，提交前对正式数据
   零影响；提交时校验基准版本，并发修改导致版本变化则返回 `409`，
   已提交数据与草稿都保持不变，界面明确标注“未提交”。

## HTTP API 摘要

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/state` | 当前可见行、焦点、版本、暂存与显式选中集合 |
| GET | `/api/nodes/{id}/state` | 任意节点（含折叠）的有效选择状态 |
| POST | `/api/filter` | 设置过滤并返回新焦点 |
| POST | `/api/navigate` | 键盘导航（不改选择） |
| POST | `/api/expand` | 展开/折叠分支 |
| POST | `/api/toggle` | 单行三态切换 |
| POST | `/api/batch`、`/api/batch/undo` | 批量选择与整体撤销 |
| POST/PUT/DELETE | `/api/nodes...` | 节点增删改 |
| POST/GET/DELETE | `/api/stage...` | 本地暂存、查看、丢弃 |
| POST | `/api/stage/commit` | 带版本校验的提交（冲突返回 409） |
| GET | `/api/audit` | 按调用先后排列的审计记录 |
