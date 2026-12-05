# 20261205

Repository initialized for 20261205.

# 浏览器缩放审计器（Browser Zoom Auditor）

在本地测试页面上以 **125% / 150% / 200%** 缩放与**窄屏视口（375×800）**运行布局审计，检测：

- 文字截断（`nowrap` / 省略号 / 固定边界垂直裁切）
- 固定高度溢出（内容被裁切且没有可滚动容器承载）
- 触控目标过小（小于 44×44 CSS 像素）
- 键盘焦点越界（Tab 可聚焦但元素在可视视口之外）

零第三方依赖：Go 标准库提供本地服务与版本化 API，前端为原生 HTML/CSS/JS。

## 运行

```bash
go run . -addr 127.0.0.1:8080 -data .
# 或先构建
go build -o zomaudit . && ./zomaudit -addr 127.0.0.1:8080 -data .
```

浏览器打开 `http://127.0.0.1:8080/`。测试页面位于 `testpages/`，审计状态持久化在
`data/audit-state.json`。

## 测试

```bash
go test ./...          # 存储与版本化 API 的 Go 单元测试
npm test               # 引擎与调度器的 Node 单元测试（node --test，无需依赖）
```

## 目录结构

- `main.go` / `internal/server`：本地 HTTP 服务、版本化 REST API、测试页面托管
- `internal/store`：审计状态持久化（页面版本、组合结果、问题记录）
- `web/`：审计仪表盘（`index.html`、`css/app.css`、`js/`）
  - `js/engine.js`：纯检测函数，可在 Node 下直接单测
  - `js/runner.js`：沙箱 iframe 生命周期、组合调度、取消与句柄清理
  - `js/app.js`：界面交互、问题跳转、筛选、页面编辑、记录清理
- `testpages/`：四个本地测试页面（含正常滚动对照组）

## 需求与实现对照

### 检测什么、如何避免把正常滚动误报为问题

| 需求 | 实现 |
| --- | --- |
| 文字截断 | `engine.detectTextClipped`：`white-space:nowrap`/`text-overflow:ellipsis` 且 `scrollWidth>clientWidth`，或 Range 测量出文本底部被裁切 |
| 固定高度溢出 | `engine.detectFixedOverflow`：固定像素高度 + `overflow:hidden/clip` + 内容溢出，且 `nearestScrollable` 找不到任何可滚动祖先才判为问题 |
| 正常滚动区分 | `overflow:auto/scroll` 的容器与文档级滚动会被识别为正常访问路径；每个组合记录 `scrollOk` 与 `scrollNote`，与溢出问题分开存储和展示 |
| 触控目标过小 | `engine.detectTinyTarget`：仅检查可交互元素，阈值 44×44 CSS 像素，证据含实测宽高 |
| 键盘焦点越界 | `engine.evaluateFocusOrder`：对每个可聚焦元素执行 `focus({preventScroll:true})`，再比较焦点矩形与当前视口，避免浏览器自动滚动造成误报 |

每条问题都关联 **元素（稳定 CSS 选择器 + 标签/类名/文本提示）、测试视口、缩放比例与测量证据**
（指标、阈值、实测数值、说明）。

### 版本对应的数据与增量重跑

- 页面内容经 SHA-256 生成 12 位版本号；检测规则带 `engineVersion`。
- `GET /api/v1/audits` 只有在**页面版本与引擎版本同时匹配**时返回缓存（200），
  否则返回 `409`，前端仅对该组合重新测量。
- 在仪表盘编辑并保存页面后版本号变化，下次审计只有该页面的视口×缩放组合失效重跑，
  其他页面继续命中缓存。
- 服务端在 `POST /api/v1/audits` 时强制盖写客户端提交的版本号，结果只能描述磁盘上的当前内容。
- 同一元素/类型/组合的已解决问题在重跑后保持“已解决”，人工结论不丢失。

### 问题、元素与视口之间的跳转

- 问题清单支持按类型、视口、状态筛选；点击问题即恢复该问题记录的
  **页面 + 视口尺寸 + 缩放**，在预览 iframe 中滚动到元素并用高亮框标注。
- 缩放保存在 iframe 文档上，跳转时按目标问题的缩放应用，不重置用户当前的预览缩放。

### 取消任务的收尾

- 取消通过 `AbortController` 中止进行中的 fetch，并停止后续组合调度。
- `AuditRunner` 的 `finally` 与 `dispose()` 释放沙箱 iframe、`load` 监听、
  `setTimeout`、`requestAnimationFrame`；预览跳转的临时句柄由
  `detachPreviewListeners()` 统一回收，`beforeunload` 再兜底一次。

### 记录清理不删除未解决项

- `POST /api/v1/cleanup` 在存在任何 `open` 问题时返回 409 并保留全部数据；
  只有所有问题均为 `resolved` 时才清空问题与组合记录。

## API 摘要（均带 `/api/v1` 前缀）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/config` | 引擎版本、视口与缩放矩阵 |
| GET | `/pages` · `/pages/{id}` | 页面清单与源码（含内容版本） |
| PUT | `/pages/{id}` | 保存页面修改并刷新版本 |
| GET | `/audits?...` | 版本匹配返回 200 缓存，否则 409 要求重跑 |
| POST | `/audits` | 上报一个组合的测量结果与问题证据 |
| GET | `/findings?status=` | 问题列表 |
| PUT | `/findings/{id}` | 切换 open/resolved |
| POST | `/cleanup` | 仅当无未解决项时清理记录 |
| GET | `/snapshot` | 完整状态快照（调试用） |
