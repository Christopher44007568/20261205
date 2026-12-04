# ARIA 角色与名称检查器

针对本地页面片段的 ARIA 角色与可访问名称检查器。前端在浏览器中扫描
`web/fragment.html` 片段，Go 提供本地联调用的 mock API。

## 功能

- 四类诊断：重复可访问名称、错误父子角色（required context / owned
  elements）、缺失可访问名称、无效属性组合（角色不支持的属性、非法取值、
  命名禁止、`aria-hidden` 可聚焦等）。
- DOM 树定位问题：点击诊断的"定位"在树中展开并闪烁目标行，同时在片段中
  叠加高亮，均不改变当前树选择与页面 DOM 选择。
- 详情面板展示浏览器计算后的可访问关系：角色（显式/隐式）、可访问名称及
  来源、`aria-labelledby`/`aria-describedby` 引用解析状态、所需父子角色
  匹配情况、可见性与可聚焦性。
- 跨根引用：`aria-labelledby` 等 idref 跨 shadow root / document 边界时
  报告 `cross-root-ref`；引用不存在时报告 `missing-ref`。
- 动态更新：`MutationObserver` 驱动增量重算——修复一个属性只重算相关
  子树（含引用它的节点与重复名称作用域）；删除节点后其诊断立即失效。
- 隐藏与不可见分别处理：`hidden` / `display:none` / `aria-hidden` 的子树
  不参与检查（计入 skipped）；`visibility:hidden` / `opacity:0` 的节点仍
  被检查，但诊断标记为"不可见样式"并单独统计。

## 运行

```sh
go run ./cmd/server -addr 127.0.0.1:8899 -web web
# 打开 http://127.0.0.1:8899/
```

## Mock API（本地联调）

- `GET /api/aria/empty-sample` — 空结果样例，页面用"对比空结果样例"按钮
  校验自身扫描输出的结构。
- `POST /api/aria/role-check` — 角色检查。`operationId` 相同的操作只生效
  一次（重复提交返回缓存结果并置 `duplicate=true`）；mock 会让部分项首次
  失败，重试时页面只提交失败项（新 `operationId`，`attempt>=2`），成功项
  保留不重算。

## 测试

```sh
go test ./...                 # mock API 幂等/重试语义
cd test && npm install && node --test   # jsdom 下的检查器行为测试
```
