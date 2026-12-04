# ICU 消息编辑工作台

支持变量、`plural`、`select` 与嵌套消息的本地化编辑工作台。Go 提供版本化的
本地接口与 ICU 引擎，浏览器端用同构的 ES Module 引擎做即时校验和多语言预览，
全程不访问任何外部服务。

## 运行

```bash
go run ./cmd/server          # 默认 :8080，可用 ADDR=127.0.0.1:18077 覆盖
npm test                     # 前端 ICU 引擎与状态机测试（Node 内置 test runner）
go test ./...                # 后端全部单元/接口/跨语言一致性测试
```

打开 `http://localhost:8080`：左侧为消息键列表，中间是分语言编辑器与校验结果，
右侧使用多组本地参数对所有语言实时预览。

## 目录结构

```
cmd/server/main.go            HTTP 服务，go:embed 托管前端静态资源
internal/icu/                 Go ICU 引擎：parser / plural / diagnostic / formatter
internal/store/               内存版本库（含历史版本）与种子数据
internal/api/                 JSON 接口与接口测试
cmd/server/assets/            前端（原生 ES Module，无构建步骤）
  js/parser.js                与 Go 同构的解析器
  js/plural.js                各语言复数规则（en/zh/ru/ar/fr 等）
  js/validator.js             三类问题分开报告，递归覆盖嵌套消息
  js/formatter.js             本地预览渲染
  js/state.js                 草稿、后台合并、预览缓存与复制规则
testdata/cases.json           Go 与 JS 共用的跨语言测试夹具
```

## 需求对照

- 变量 / 复数 / 选择 / 嵌套：解析器支持 `{name}`、`{n, plural, offset:1 …}`、
  `{g, select, …}`，分支内可再嵌套任意参数，`#` 仅在 plural 分支内表示数字。
- 即时括号与变量校验：编辑器每次输入触发 `validate`，括号不匹配、未闭合引号、
  非法选择器等带位置返回；变量在整棵嵌套树上递归收集。
- 三类问题分别报告：`missing_variable`、`extra_variable`、
  `missing_plural_branch`（select 缺 `other` 为 `missing_select_branch`），
  UI 按 kind 分组展示。复数分支要求随语言变化（如 ru 需要 one/few/many/other）。
- 错误互不阻断：每个键、每种语言独立校验；`broken.sample` 等错误键不影响其他
  合法键的校验与预览，预览中缺失变量保留 `{name}` 占位并附带 issue。
- 多语言多参数预览：种子内置 zero/one/few/many 四组本地参数，对 5 种语言同时
  渲染；参数可通过 “Import parameters” 导入 JSON 替换。
- 版本化接口：`GET /api/messages?version=N` 返回与请求版本对应的数据，
  `POST /api/messages` 携带 `baseVersion`；过期写入返回 `409`，历史版本在内存中保留。
- 改默认语言不丢草稿：`setDefaultLocale` 只切换查看语言，各语言 draft 原样保留；
  服务端提交也只合并传入字段，其余语言消息不变。
- 导入参数只重算受影响预览：预览缓存键包含参数序列化结果，未变化的命中缓存，
  变化的键才重新渲染。
- 复制消息不复制运行时变量值：`duplicateMessage` 只复制 ICU 文本，参数集不属于
  消息数据，不会被带入新键。
- 后台返回不覆盖未提交内容：轮询/可见性刷新拿到远端文档后，`applyRemote`
  跳过旧版本，并对标记 `dirty` 的语言保留本地草稿，只更新未修改的语言与基线。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/messages?version=N` | 取指定版本（缺省取最新），附本地示例参数集 |
| POST | `/api/messages` | 按 `baseVersion` 提交草稿，冲突返回 409 |
| POST | `/api/validate` | 服务端校验，返回分组 diagnostics 与变量列表 |
| POST | `/api/preview` | 服务端渲染单条消息预览 |
| GET | `/api/health` | 健康检查 |
