# 浮层层级调试器（Layer Stacking Debugger）

面向复杂单页应用的浮层层级调试工具，在同一视图中展示弹层、菜单、提示的
stacking context、z-index、裁剪祖先与滚动容器，并计算实际遮挡关系。

## 运行

```bash
go run ./cmd/server -addr 127.0.0.1:8123 -root web
# 打开 http://127.0.0.1:8123/
```

本地服务的每个响应都带版本标识：

- 响应头 `X-LayerDebug-Server-Version: layerdebug-server/1.0.0`
- 接口 `GET /__layerdebug/version`、`GET /__layerdebug/health`

服务只负责静态文件与版本声明，不读取或修改页面的元素选择。

## 测试

```bash
node --test     # 分析内核、增量重算、草稿归属、集成链路
go test ./...   # 服务版本头、版本接口、静态资源
```

## 目录

- `web/debugger/stackutil.js`：层叠上下文判定、七阶段绘制顺序、矩形相交（纯函数）
- `web/debugger/analyzer.js`：遮挡图、祖先链、裁剪后有效矩形、按作用域版本增量重算
- `web/debugger/collector.js`：DOM 采集为纯描述符，调试器自身节点被排除
- `web/debugger/panel.js` 与 `panel-template.js`：Shadow DOM 调试面板
- `web/debugger/highlight.js`：Top Layer 高亮覆盖层
- `web/debugger/draft-store.js`：取消任务的草稿存储，强制记录所属对象
- `web/debugger/main.js`：装配、拾取、缩放重测、MutationObserver 接线
- `web/`：演示 SPA（弹窗、抽屉、菜单、Tooltip、滚动容器、裁剪祖先、缩放切换）
- `cmd/server/`：带版本标识的 Go 本地服务

## 需求落点

- 同视图展示层叠上下文、z-index、裁剪祖先、滚动容器与实际遮挡：`analyzer.js` 与 `panel.js`
- 切换元素并查看遮挡：面板列表、拾取模式、`occlusionFor()`
- 选中元素展示影响遮挡的祖先链：`ancestorChain()`
- 修改一个 z-index 只重算相关关系：以最近公共层叠作用域的版本号作为 pair 缓存签名，见 `applyZIndexChange()` 与 `_recomputeAffected()`，无关 pair 对象直接复用
- 筛选隐藏节点不删除底层关系：隐藏节点始终保留在描述符与 pair 缓存中，仅在 `occlusionFor(id, { includeHidden: false })` 做视图级过滤
- 页面缩放后重新测量：监听 `resize` 与 `visualViewport`，`geometryChanged()` 提升所有作用域版本并重测几何，绘制顺序本身保留
- 调试面板不改变页面层级：面板与高亮层均通过 Popover API 进入 Top Layer，样式封装在 closed shadow root；采集器通过 `data-layerdebug-owned` 跳过自身节点
- Go 服务标明响应版本且不改变页面选择：仅静态服务加版本响应头和版本接口
- 取消任务后暂存内容记录所属对象：`DraftStore.addDraft()` 强制要求 `ownerId`，草稿可按所属对象查询并持久化到 localStorage
