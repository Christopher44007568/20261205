# AGENTS.md

## 项目概述

伪本地化预览工具：对本地中文界面字符串生成不同膨胀比例的确定性伪译文，
保护变量/占位符、链接与键盘快捷键，提供极端长度下的截断控件定位；
Go 数据服务带响应版本并支持版本比较；导入/重放旧数据只进入本地暂存，
不得冒充最终提交。Go 后端 + `cmd/server/assets/` 原生 ES Module 前端，
无构建步骤、无第三方运行时依赖。

## 目录约定

- `internal/pseudo/`：纯函数伪本地化引擎（分词、哈希、PRNG、生成），
  不依赖 HTTP；与 `cmd/server/assets/js/engine.js` + `tokens.js` 逐字节对等，
  黄金输出固定在 `testdata/cases.json`。
- `internal/store/`：34 条种子目录与版本化提交历史（内存、乐观并发）。
- `internal/api/`：统一版本信封、版本头、HTTP 路由与接口测试。
- `cmd/server/main.go`：`go:embed all:assets` 托管前端并启动服务。
- `cmd/server/assets/js/`：浏览器端同构引擎、状态机、存储、API 客户端、
  截断审计、版本比较与 DOM 接线。
- `testdata/`：Go/JS 共用黄金夹具与 Node 原生测试。
- `scripts/smoke.sh`：真实服务 curl/jq 冒烟。

## 编码规则

- 伪译文必须确定性：种子只来自原文（`pseudoloc-v1:<source>` 的 FNV-1a32），
  禁止引入运行时随机/时间；改算法需重新生成 `testdata/cases.json` 并同步 Go/JS。
- 受保护片段（变量、链接、快捷键）必须原样、按序、按次数保留；渲染只扩展
  文本段，不得对受保护子串做替换或转义破坏。
- 切换膨胀比例只允许重算文本与重测布局，不得改动原文、暂存记录或控件树身份
  （稳定 `data-control-id` / `data-pl-label`）。
- 导入或重放的旧数据一律 `stage:"staging", committed:false`；旧数据自带的
  提交声明只能记为 `claimedCommitVersion`，禁止自动写入服务端提交历史。
- 只有 `POST /api/commits`（带正确 `baseDataVersion`）能产生最终修订；
  过期基准返回 409。失败响应必须是显式 `ok:false` + error code，前端不得
  把失败渲染成成功。
- Go 仅用标准库；JS 测试只用 `node:test` 与内置模块，`npm test` 必须离线通过。

## 测试与运行

- `go test ./...` 与 `npm test` 都必须通过。
- `go run ./cmd/server`（默认 `:8080`，`-addr`/`ADDR` 可覆盖）后打开 `/`。
- `bash scripts/smoke.sh` 做端到端冒烟；修改引擎后运行
  `node scripts/gen-golden.mjs` 更新黄金夹具并跑两侧测试。
