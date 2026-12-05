# Concept Atlas · 跨语言文档锚点映射器

一个无构建依赖的 Go + 原生 Web 应用：用稳定概念 ID 连接中文、英文和日文文档章节，生成与标题文本无关的页内锚点，并管理旧链接、语言切换和发布门禁。

## 运行

```bash
go run .
# 默认 http://localhost:3000
ADDR=:9000 go run .
PORT=9000 go run .
```

前端资源通过 `go:embed` 打包，不需要 Node.js 构建。Go 请求代理向页面下发可直接渲染的模拟文档载荷。

## 演示路径

- 从左侧章节滚动到「快速开始」，切换语言后阅读位置仍定位到同一概念，三语锚点均为 `#concept-quickstart`。
- 点击「定位预览」查看当前概念在三种语言中的标题和锚点映射。
- 右侧旧链接 `#install-guide`、`#deploy-old` 为初始悬空链接；修复后可查看原 URL 与来源保持不变。
- 初始中文版本故意包含一个重复概念 ID 和一个缺失概念 ID。点击「修复概念 ID」后，发布门禁从阻止转为通过。
- 标题可直接改写；页内锚点仍由概念 ID 生成。
- 删除章节后，受影响链接保留目标概念并进入「待处理」，不会按相近标题自动回退。

也可以直接打开旧路径验证入口，例如 `/docs/zh/install-guide`：悬空链接会自动打开修复对话框；`/docs/en/install` 会按概念解析到 `Quick start`。

## 核心规则

- 概念 ID 是跨语言章节的唯一连接键；标题只负责展示。
- 锚点固定由概念 ID 生成，格式为 `#concept-{concept_id}`。
- 同一语言版本中重复概念 ID、章节缺失概念 ID、概念未覆盖全部语言版本，都会阻止发布。
- 旧链接只按显式目标概念解析，不做标题相似度匹配。
- 删除目标章节会保留旧 URL、来源和概念关系，并把链接标记为待处理。

## API

| 方法与路径 | 用途 |
| --- | --- |
| `GET /api/proxy/documents?lang=zh` | Go 请求代理返回可渲染模拟载荷、状态码、延迟和 `renderable` 标记 |
| `GET /api/state?lang=zh` | 当前内存状态与校验结果 |
| `PATCH /api/sections/{id}` | 修改概念 ID 或标题 |
| `DELETE /api/sections/{id}` | 删除章节并分离受影响链接 |
| `POST /api/links/{id}/repair` | 显式重映射旧链接，保留原始来源 |
| `POST /api/publish` | 发布门禁；重复或缺失概念 ID 返回 `409 blocked` |
| `POST /api/reset` | 恢复初始模拟数据 |

`GET /api/proxy/documents?simulate=error` 可验证代理异常状态：返回 `502`、`status: "degraded"` 且不包含渲染载荷。

## 验证

```bash
go test ./...
node --check web/app.js
```
