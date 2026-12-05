# RTL 流程设计器外壳

一个零外部依赖的 LTR/RTL 方向感知流程设计器。Go 内嵌并提供前端资源、本地 mock
骨架服务；浏览器端使用原生 ES Module 完成节点拖拽、连线、面板、菜单、撤销与双视图
结论同步。

## 运行

```bash
go run . -addr 127.0.0.1:8080
# 或
go run ./cmd/server -addr 127.0.0.1:8080
```

打开 `http://127.0.0.1:8080/`。

## 本地 mock 骨架

`GET /api/flow-skeleton` 返回固定字段骨架。别名：`/api/diagram`、`/api/skeleton`、
`/api/bootstrap`。每次响应均包含：

```json
{
  "schemaVersion": "flow-skeleton.v1",
  "requestId": "mock-... ",
  "direction": "ltr",
  "responseTimeMs": 12.345,
  "serverTime": "...",
  "skeleton": {
    "version": "flow-skeleton.v1",
    "fields": ["..."],
    "nodeFields": ["id", "kind", "label", "code", "status", "x", "y", "width", "height", "lane", "description"],
    "edgeFields": ["..."],
    "panelFields": ["..."],
    "menuFields": ["..."],
    "statusFields": ["..."]
  },
  "canvas": {"width": 960, "height": 600, "grid": 20, "logicalOrigin": "inline-start"},
  "nodes": [],
  "edges": [],
  "panels": [],
  "menus": [],
  "statuses": []
}
```

字段结构固定，节点逻辑坐标固定，不因 RTL 请求而改变。服务端保留实测响应时间：
`responseTimeMs`、`X-Response-Time-Ms`、`X-Response-Time` 和 `Server-Timing` 使用同一个
计时值。可用 `?delayMs=120`（也支持 `responseDelayMs` / `delay`）模拟慢响应；服务会真实
等待并在结果中保留完整耗时。

## 方向处理三层分离

1. **图标层**：仅 `.directional-icon` 在 RTL 下 `scaleX(-1)`，改变视觉朝向。
2. **布局层**：画布面板使用 flex 主方向，RTL 下自动把检查器放到逻辑末端；菜单用
   `inset-inline-end` 展开，随文档方向改变展开侧。
3. **坐标层**：节点模型永远保存逻辑坐标 `x/y`。渲染时 RTL 的视觉 X 为
   `canvasWidth - x - width`；拖拽时逻辑位移为 `rtl ? (-pointerDx, pointerDy) : (pointerDx, pointerDy)`。
   因此 RTL 下把节点拖向逻辑右侧，模型 `x` 增大、视觉 X 减小，连线和箭头仍按
   `source -> target` 的逻辑关系绘制。

英文状态与代码标识符是独立的 LTR 岛：

- `.status-token`、`.code-token` 均带 `dir="ltr"`、`unicode-bidi: isolate`、
  `writing-mode: horizontal-tb`，且显式 `transform: none`。
- `ACTIVE`、`DRAFT`、`ARCHIVED` 等状态不会被 RTL 方向重排或镜像。
- 节点 ID、`FLOW_*` 标识符、边 ID 始终保持水平 LTR。

## 交互与状态

- 节点拖拽、方向键和检查器 `+24/-24` 都更新同一逻辑坐标模型；连线按稳定节点 ID
  重算，选择集也按 ID 保持，不依赖屏幕位置。
- 每次方向切换、移动、重置前记录不可变布局快照，包含 `direction`、`nodes`、`edges`、
  `selectionIds` 与焦点目标。撤销 RTL 切换会恢复原布局、原方向和原焦点。
- 双视图同步：画布视图和结构视图各自确认结论。同步时按确认顺序与时间选择最近确认的
  结论作为唯一有效布局；旧结论的完整布局进入 `archive`，仅留档，不再生效。
- 迟到骨架响应只进入留档，不覆盖当前布局；重载后失效的确认结论同样只留档。

浏览器调试接口 `window.flowDesigner` 暴露 `getState()`、`setDirection()`、
`moveNodeBy()`、`visualRect()`、`confirmView()`、`syncViews()`、`undo()` 等，便于本地核对。

## 测试

```bash
go test ./...      # 固定契约、字段稳定性、响应时间、路由别名、静态页
npm test           # 几何镜像、拖拽换算、模型映射、撤销焦点、双视图归档
bash scripts/smoke.sh
```

另已用无头 Chromium 验证：RTL 拖拽逻辑坐标、状态/代码 LTR 隔离、图标 transform、
方向切换后的撤销焦点恢复，以及双视图同步后的归档与胜出结论。
