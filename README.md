# 焦点可见性策略编辑器（Focus Visibility Policy Editor）

本地运行的焦点轮廓策略编辑器：在键盘、鼠标、触摸和高对比度场景下，对**真实控件**的
焦点轮廓进行遮挡、滚动裁剪与 WCAG 对比度分析。Go 标准库提供本地请求处理器，前端为零
依赖原生 ES Module，示例与生产主题均保存在本地。

## 运行

```bash
go run ./cmd/focuseditor -addr 127.0.0.1:8088 -web web -data data
# 打开 http://127.0.0.1:8088
```

- 可编辑策略持久化在 `data/policy.json`（首次启动自动播种，临时文件 + rename 原子写入）。
- 生产主题位于 `web/themes/*.json`，标记 `production: true`，前端与后端都不会改写它们。

## 测试

```bash
go test ./...          # 后端：原子导入、校验、稳定字段顺序、显式状态码
cd web && npm test     # 前端：对比度、遮挡、隐藏元素、导入、事务监听器回收
```

## 需求与实现对照

- 四种场景对比真实控件：`web/index.html` 包含原生控件、嵌套卡片/自定义 chip、滚动容器、
  z-index 浮层和隐藏控件；分析逻辑在 `web/js/core/analysis.js`、`web/js/core/geometry.js`。
- 真实遮挡与滚动裁剪：`web/js/dom/measure.js` 读取 `getBoundingClientRect`、滚动祖先裁剪
  矩形和 `elementFromPoint` 实测遮挡元素，纯函数 `analyzeOcclusion` 计算可见比例。
- 颜色/宽度/偏移即时预览：草稿只写入 `<style id="fv-preview-style">`（`web/js/dom/ring.js`），
  不发请求、不改生产主题；点击“应用到本地策略”才调用 `PUT /api/policy`。
- 嵌套元素与自定义组件可操作：嵌套按钮与 `role="button"` chip 保持独立焦点与
  Enter/Space 键盘触发（`web/js/dom/controls.js`）。
- 导入失败不留半应用主题：前端 `parseImport` 先校验；后端 `Store.Import` 先完整解析+校验，
  通过后才通过临时文件 rename 原子替换，任何失败都保留旧策略（`internal/policy/store.go`）。
- 高对比度系统设置变化重算：`matchMedia('(forced-colors: active)')` 的 change 事件在
  `EditorSession` 内注册，触发重新测量与分析；强制颜色下轮廓使用系统色并要求 7:1。
- 隐藏组件无虚假对比度问题：`isVisible` 在分析前排除 `display:none`、`visibility:hidden`、
  零尺寸、`opacity:0` 元素，报告单独统计 `hiddenSkipped`。
- 事务结束回收监听器：每次打开编辑器创建一个 `EditorSession`
  （`web/js/core/session.js`），关闭事务或 `pagehide` 时移除全部 DOM 与 MediaQuery 监听；
  “重新进入”开启全新事务。
- Go 请求处理器返回字段顺序稳定的响应与明确状态：所有接口返回固定顺序信封
  `{status, code, message, policy, themes, issues}`，结构体标签保证 JSON 字段顺序，
  成功 200、校验/导入失败 422、请求错误 400（`internal/server/server.go`）。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 本地服务健康状态 |
| GET | `/api/policy` | 当前生效策略 |
| PUT | `/api/policy` | 校验并应用策略（失败返回 422 且保留旧策略） |
| POST | `/api/policy/import` | 原子导入；解析或校验失败时旧策略不变 |
| POST | `/api/policy/reset` | 恢复启动时策略 |
| GET | `/api/themes` | 本地只读生产主题列表 |

## 目录

```
cmd/focuseditor/      服务入口
internal/policy/      策略模型、校验、原子存储（含 Go 测试）
internal/server/      HTTP 处理器与稳定响应信封（含 Go 测试）
web/js/core/          纯逻辑：颜色/对比度、几何遮挡、策略、分析、事务、API
web/js/dom/           DOM 测量、轮廓预览、表单绑定、报告渲染
web/test/             Node 内置测试运行器的单元与伪 DOM 集成测试
web/themes/           本地只读生产主题 JSON
```
