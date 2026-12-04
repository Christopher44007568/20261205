# formerr — 多语言表单错误呈现器

错误以**稳定代码 + 结构化参数**保存和传输（从不拼接成整句字符串），呈现时按
用户语言（`zh-CN` / `en-US` / `ja-JP`，并兼容 `zh`/`en`/`ja` 等别名）解析
模板并插值；字段身份（`FieldKey`、DOM `id`、`data-field`、焦点选择器）完全
由字段键派生，与语言无关。切换语言只重算消息，不移动字段定位、不改动表单数据。

仅依赖 Go 标准库，`go.mod` 声明 `go 1.23`（已用 Go 1.24.4 与 1.27.4 验证），无第三方依赖。

## 需求与实现对照

| 需求（验收口径） | 实现位置 | 可执行证据 |
| --- | --- | --- |
| 错误用代码加参数而非拼接字符串 | `internal/i18n/catalog.go`（`Code`/`Params`/`Interpolate`）、`internal/formerr/model.go`（`ErrorRecord.Code` 与 `Params` 分离的 JSON 模型） | `TestCodeAndParamsStoredSeparately`、`demo` 场景 1/2 |
| 按用户语言显示并保留字段定位 | `internal/i18n/locales/*.json`（三语版本化目录）、`internal/formerr/presenter.go`（`Render`）、`internal/render`（HTML 锚点/autofocus） | `TestSameError_FieldAndFocusIdenticalAcrossLocales`、`TestHTML_SameAnchorsAndFocusAcrossLocales`、HTTP `TestHTTP_LanguageSwitchKeepsFocusAndData` |
| 三种语言下同一错误字段和焦点一致 | 焦点/锚点只由 `FieldKey` 派生：`FieldRegistry.FocusSelector` → `#field-<key>`；全局焦点 `SelectFocusGroup` 与语言无关 | 三语测试断言 `Field`/`ElementID`/`Focus`/`Presentation.Focus` 完全相等，消息文本互不相同 |
| 未知错误代码显示可诊断回退 | `presenter.renderViewError` 走 `diagnostic.unknown_code` 模板；模板缺失时还有纯文本兜底 | `TestUnknownCode_DiagnosticFallback`（三语均含代码、字段、语言、原始参数） |
| 代码与参数分离保存；未知代码显示字段、语言、原始参数 | `ErrorRecord` JSON 标签；`Diagnostic{Field,Locale,Code,Params,Reason}`；`i18n.ParamsJSON` 稳定排序 | `Presentation.Diagnostics` 断言；`data/render-input.json` 中 `unknown.code.phone_format` 样例 |
| 切换语言后同一错误定位同一字段，表单数据不因消息更新变化 | `internal/formerr/session.go`（`FormSession.SetLocale` 只重渲染；`Data()` 返回防御性副本） | `TestLanguageSwitch_KeepsFieldAndFormData`（切换前后 `reflect.DeepEqual`）、`TestSessionDataDefensiveCopy` |
| 多错误共用字段按严重度与首次出现顺序合并 | `internal/formerr/merge.go`（`MergeByField` 分组保序；组内主错误=严重度最高、平局取最早；`SelectFocusGroup` 同规则） | `TestMergeByFieldSeverityThenFirstOccurrence`、`TestMergeTieKeepsEarliestAndFieldOrder`、`demo` 场景 4 |
| Go 接口桩为异常分支返回候选，支持版本比较 | `internal/i18n/resolve.go`（`CatalogLoader`/`CatalogProvider` 接口、`ResolveCatalog` 候选排序）、`version.go`（semver 解析/比较/兼容） | `TestStubExceptionBranchReturnsCandidates`（桩返回错误+6 个候选，按版本选出 `1.10.0`）、`TestParseVersionAndCompare`、`demo` 场景 7 |
| 删除来源对象后增量更新只重算受影响区域 | `internal/formerr/incremental.go`（区域缓存 + `Delta` + `RegionCalls` 计数；`DeleteSource`/`UpsertSource`/`SetLocale`） | `TestIncremental_DeleteSource_OnlyAffectedRegions`（无关字段区域调用数保持 1）、`TestIncremental_DeleteSource_RemovesDisappearedField`、`TestIncremental_UpsertSourceAffectsOnlyItsFields`、HTTP `TestHTTP_DeleteSourceIncremental` |
| 批量多条记录分别保留成功项和失败项 | `internal/formerr/batch.go`（`BatchReport.Succeeded`/`Failed` 不相交分区；逐项错误不中断整批） | `TestBatch_PreservesSuccessAndFailureSeparately`、`TestBatchDefaultWorkerValidation`、CLI `batch` |
| 重试不得重复执行 | `Ledger`（成功台账 + 每 ID 执行计数）；已成功 ID 重放走 `Replayed` 不调用 worker；`RetryFailed` 只重试失败项 | `TestBatch_RetryDoesNotDuplicateExecutions`（成功项 worker 调用恒为 1）、`batch --repeat 2` 产物 |
| 端到端可验证 | `scripts/verify.sh`（gofmt/vet/test/build/demo/render/batch/HTTP 八步）、`cmd/formerr`（`demo` 49 项断言） | `verify-report.txt`（运行 `bash scripts/verify.sh` 生成 `ALL CHECKS PASSED`） |

## 快速开始

```sh
go test ./... -count=1        # 全部单元/契约测试
bash scripts/verify.sh         # 八步端到端校验并写 verify-report.txt
go run ./cmd/formerr demo      # 49 项验收断言的中文场景演示
```

```sh
# 渲染代码+参数记录为三语视图模型（JSON），可选输出 HTML 表单
go run ./cmd/formerr render --input data/render-input.json --locale ja-JP --html /tmp/form-ja.html

# 批量处理：首跑分离成功/失败；--repeat 2 用同一台账演示重试不重复执行
go run ./cmd/formerr batch --input data/batch-records.json --repeat 2

# 启动本地演示服务（HTML 语言切换 + JSON API + 增量删除）
go run ./cmd/formerr serve --addr 127.0.0.1:18099
# 打开 http://127.0.0.1:18099/?lang=zh-CN | en-US | ja-JP
```

## 数据模型：代码与参数分离

错误事实是语言无关的 `ErrorRecord`，消息字符串从不入库：

```json
{
  "id": "e-email-length",
  "field": "email",
  "code": "validation.min_length",
  "params": { "min": 6, "actual": 2 },
  "severity": "warning",
  "sourceId": "src-validation"
}
```

- `code` 是稳定点分代码（如 `validation.email`、`validation.range`、
  `diagnostic.unknown_code`），三语目录以 `code -> 模板` 映射。
- `params` 是结构化参数，模板用 `{name}` 插值；数字、布尔、JSON 标量均按
  确定性规则格式化，缺失占位符会被收集到 `ViewError.Missing`。
- 未知 `code` 不报错、不返回空串：用 `diagnostic.unknown_code` 模板生成回退
  消息，其中包含原始代码、字段、规范语言和排序后的原始参数 JSON；同时输出
  结构化 `Diagnostic` 供日志/监控消费。
- `severity` 取值 `critical > error > warning > info`；空值归一为 `error`。

## 核心 Go API

```go
presenter := formerr.NewPresenter()                 // 内置三语目录
presentation, _ := presenter.Render("ja-JP", records)

presentation.Focus.Selector                         // "#field-email"，与语言无关
presentation.Fields[0].Message                      // 日语插值消息
presentation.Diagnostics                            // 未知代码诊断

session := formerr.NewFormSession(presenter, "zh-CN", formData, records)
session.SetLocale("en-US")                          // 只重渲染消息
session.Data()                                      // 表单数据原样不变（防御副本）

ip := formerr.NewIncrementalPresenter(presenter, "zh-CN")
ip.Sync("zh-CN", sources, records)
delta, _ := ip.DeleteSource("src-validation")      // 只重算受影响区域
ip.RegionCallCount(formerr.FieldRegion("name"))     // 无关区域缓存命中

ledger := formerr.NewLedger()
batch := formerr.NewBatchProcessor(presenter, ledger)
report := batch.Process(records)                    // report.Succeeded / report.Failed
batch.Process(records)                              // 成功项 Replayed，worker 不重复执行
```

目录/版本候选扩展点：

```go
selection, err := i18n.ResolveCatalog("en-US", primaryLoader, candidates, requiredVersion)
// primaryLoader 是 i18n.CatalogLoader 接口；测试桩可在异常分支返回 error，
// candidates 为不同 schema_version 的 *i18n.Catalog；按 semver 比较选择
// 与 required 同主版本且不低于 required 的最高版本候选。
```

## HTTP API（`formerr serve`）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | 健康检查 `{"status":"ok"}` |
| GET | `/?lang=zh-CN\|en-US\|ja-JP` | 服务端渲染 HTML 表单：`data-field`/`id="field-*"`/`role="alert"`/`autofocus`，回显表单数据 |
| GET | `/api/presentation?lang=` | 返回 `Presentation` JSON（字段视图、合并结果、焦点、摘要、诊断） |
| DELETE | `/api/sources/{id}` | 删除来源对象，返回 `Delta`（受影响字段、重算/缓存区域、新 Presentation） |

## 增量更新模型

呈现被划分为区域：每个字段一个 `field:<FieldKey>` 区域，外加 `summary` 与
`focus` 两个全局区域。`IncrementalPresenter` 缓存各区域视图并维护
`RegionCalls` 计数：

- `Sync` 全量加载，重算所有区域；
- `DeleteSource`/`UpsertSource` 只失效该来源记录涉及的字段区域以及
  `summary`/`focus`；未涉及字段直接复用缓存；
- `SetLocale` 失效全部消息区域（所有文案都变），但字段集合与焦点身份不变；
- `Delta` 同时给出 `AffectedFields`、`RecomputedRegions`、`CachedRegions`，
  区域计数可被测试和诊断直接断言。

## 批量处理与重试语义

- `BatchProcessor.Process` 顺序处理每条 `BatchRecord`（`ID` 即幂等键），
  单条失败写入 `BatchReport.Failed` 并携带错误信息，不中断整批；
  成功项进入 `Succeeded`，两切片按 ID 不相交且总数等于输入。
- `Ledger` 记录成功结果、每 ID 尝试/执行次数；再次 `Process` 同一批时，
  已成功 ID 返回 `Replayed: true` 且不调用 worker；失败 ID 重新执行。
- `RetryFailed` 只处理台账中最近失败的 ID。测试用脚本化 worker 模拟
  “首次瞬时失败、重试成功”和“永久失败”两种异常分支。

## 目录结构

```
cmd/formerr/            CLI：demo / render / batch / serve
internal/i18n/         代码+参数模型、三语 JSON 目录(embed)、插值、semver、候选解析
internal/formerr/       领域模型、合并、呈现器、语言会话、增量区域、批量台账
internal/render/        html/template 表单页（embed templates/form.html）
internal/httpserver/    本地 HTML/JSON/增量删除服务
data/                   render 与 batch 的示例输入
scripts/verify.sh      八步端到端校验
```

## 测试布局

- `internal/i18n/*_test.go`：版本比较/兼容、插值、三语目录加载、接口桩异常
  分支候选选择；
- `internal/formerr/*_test.go`：三语一致性、未知代码诊断、代码参数分离、
  语言切换数据不变、合并规则、增量删除区域计数、批量分区与重试幂等；
- `internal/render/html_test.go`：三语 DOM 锚点/autofocus/数据回显/诊断；
- `internal/httpserver/server_test.go`：HTTP 三语页面、JSON 焦点、删除接口。

所有测试均为标准库 `testing`，离线可跑：`go test ./... -count=1`。
