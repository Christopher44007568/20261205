# 布局偏移观测台（Layout Shift Observatory）

浏览器本地的布局偏移（CLS）观测工具：记录元素加载、字体替换、异步插入与图片
尺寸变化造成的位移，把每条偏移归因到具体容器，并支持筛选、固定问题元素、
修改前后会话对比与证据保护。Go 服务同时充当请求代理并返回页面可消费的样例数据。

## 运行

```bash
go test ./...          # Go 单元测试（样例生成、代理、元数据）
cd web && node --test  # 浏览器模块的 Node 单元测试（33 个）

go run ./cmd/server -addr :8080 -static web/static
# 打开 http://localhost:8080/
```

## 接口

- `GET /api/version`：当前 schema 版本、原因分类与服务时间元数据。
- `GET /api/samples?seed=42&count=12`：确定性样例偏移记录 + 校验和等元数据。
- `GET /api/proxy?url=<http(s)>`：请求代理，透传响应体并附加
  `X-Proxied-Url`、`X-Upstream-Status`、`X-Proxied-At` 元数据头。
- `/`：观测台静态界面。

## 浏览器模块（`web/static/js`）

- `collector.js`：`PerformanceObserver(layout-shift)`、`MutationObserver`、
  `document.fonts`、`ResizeObserver` 与 rAF 扫描，采集持续运行。
- `causes.js`：三类原因（`discrete-insertion` / `font-swap` /
  `image-size-change`，外加 `unknown`）的信号窗口归因与聚合。
- `attribution.js`：稳定选择器、目标身份与最近布局容器归因。
- `filters.js`：纯展示筛选，只调整展示范围，不暂停或改写采集。
- `pins.js`：固定问题元素；固定后仅比较同选择器 + 同原因的同类场景。
- `sessions.js`：修改前/后会话使用各自独立基线，按选择器 + 原因对齐对比。
- `version.js`：目标或条件变化后、重新执行前的版本/指纹守卫，漂移需确认。
- `reports.js` / `storage.js`：报告引用证据；被引用记录在清理时受保护，
  删除报告释放引用后才可清理。
- `samples.js`：从 Go 代理拉取样例，保留元数据并写入独立样例会话。

## 关键约束如何落实

- 筛选不影响采集：筛选是对已存储记录的派生视图，采集器与存储写入互不感知。
- 前后不同基线：每个会话保存独立 `recordIds` 与版本指纹，对比时显式传入两个会话。
- 固定只比较同类：对比连接键为 `selector + cause`，固定的 cause 不匹配则排除。
- 证据保护：`storage.refs` 维护报告到记录的引用，`clearRecords` 仅删除未引用项。
- 恢复过程：重载后恢复筛选视图并重新绑定固定元素，记录日志保持不变。
- 版本守卫：重新执行前比对 schema 与条件指纹，漂移时弹窗确认后才建立新基线。
- 代理元数据：样例携带确定性 `checksum`，转发响应保留上游状态等必要元数据。
