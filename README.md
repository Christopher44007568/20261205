# 动态语言包加载器（Dynamic Language Pack Loader）

一个零第三方运行时依赖的动态语言包加载工作台：浏览器端原生 ESM 加载器按清单版本
按需拉取语言模块，支持版本化缓存、原子语言切换、单模块失败本地回退与定向重试；
Go 标准库编写的 mock server 为每个响应标明清单版本，并提供可重复的故障注入与请求
日志，便于自动化重复测试。

## 需求与实现对照

| 需求（验收口径） | 实现位置 | 可执行证据 |
| --- | --- | --- |
| 从本地静态资源按需加载语言模块 | Go `embed` 托管 `web/` 与 `testdata/packs`；JS `Loader.switchLanguage/loadModules` + 依赖闭包；页面“按需加载报表模块”按钮 | `TestLoadModules_OnDemandUnionAndCache`、`web/test/langpack.test.js`（`loadModules loads only newly requested modules`）、`scripts/smoke.sh` |
| 支持缓存 | `internal/langpack/cache.go`（按 `版本\\0语言\\0模块` 键控的 `VersionedCache`，命中/未命中计数）；JS `web/js/langpack.js` `VersionedCache` | `TestSwitchLanguage_CommitsCompleteSnapshotAndCaches`、JS `happy switch ... second switch uses cache` |
| 版本切换 / 缓存版本更新后旧模块失效 | `Loader.SwitchManifestVersion` 拉新清单后 `Cache.InvalidateVersion(old)`；缓存键含版本，旧键同时不可达 | `TestCache_InvalidatedWhenManifestVersionUpdates`、JS `manifest version update invalidates old cache`、集成检查 `old v2 cache entries are invalidated` |
| 语言模块切换使用同一清单版本 | 每次切换捕获 `manifest.Version` 作为唯一 pin；所有请求 URL/缓存键/响应校验都用它；响应 `manifestVersion` 不一致按 `VERSION_MISMATCH` 处理 | `TestSwitchLanguage_...`（断言资源路径均含 `/v1/`）、`TestVersionMismatchResponse_TriggersFallback`、集成 `one pinned manifest version` |
| 切换语言不出现半旧半新界面 | 新 run 只从本次节点构建全新 `Snapshot.Dict`，单次赋值 `active` 后同步通知渲染；渲染器只更新 `data-i18n*` 节点 | `TestSwitch_NeverCommitsPartialNewLanguage`（在途时 active 仍是完整旧语言）、JS 同名测试、jsdom 全流程检查 |
| 单模块失败先用本地回退 | 失败路径调用 `FallbackProvider`，回退内容（含未合并保护合并）写入同一快照，状态 `degraded/source=local-fallback`，切换照常原子提交 | `TestSingleModuleFailure_FallbackNamesResource`、JS `single module failure uses local fallback...`、集成 phase B |
| 语言模块缺失可回退并显示具体资源名 | 404 信封带 `error.resource` 与 `X-Resource-Name`；`ModuleState.Resource` 记录完整资源路径，表格“具体资源名”列展示 | `TestMissingModule_ErrorNamesConcreteResource`、`TestFaultFailOnce...`、UI 表格、集成 `persistent missing module ... names the concrete resource` |
| 单个模块失败重试 / 用户重试只加载失败模块 | `RetryFailed` 只取 `degraded/failed` 节点；`RetryModule(id)` 只重试指定行；重试以 `force` 绕过缓存，成功后重建快照 | `TestRetryFailed_RequestsOnlyFailedModule`、`TestRetryModule_OnlyRetriesTheNamedModule`、JS `user retry fetches only failed modules`、集成 `user retry requests only the failed editor module` |
| Go mock server 标明响应版本，便于重复测试 | 所有 `/api/manifest` 与 `/langpack/...` 响应带 `X-LangPack-Version`、`X-LangPack-Manifest`、`X-Resource-Name`、body 内 `version/manifestVersion/resource/revision`；`POST /mock/control` 注入 `failTimes/missing`，`GET /mock/state` 提供请求序列 | `internal/mockserver/server_test.go` 7 个 HTTP 测试；`scripts/smoke.sh` curl 断言；`scripts/integration-check.mjs` 14 项 |
| 切换语言不能清空页面草稿 | 草稿是独立 `createDraftStore`（`web/js/dom-i18n.js`），渲染器绝不写 `textarea.value`；切换/重试/版本切换均不调用 `clear()` | `web/test/dom.test.js`（假 DOM 断言草稿值不变）、jsdom 全流程中切换 en/zh、注入故障后草稿仍在 |
| 并发修改：未解决依赖让加载保持待处理 | 依赖图静态分析（环检测）+ 运行时依赖闸门；依赖缺失/未就绪/硬失败时依赖方保持 `pending`（`DEPENDENCY_UNRESOLVED/DEPENDENCY_CYCLE`），不发请求、不入快照 | `TestUnresolvedDependency_KeepsLoadPending`、`TestDependencyCycle_KeepsPending`、`TestHardFailedDependency_KeepsDependentPending`、JS 同名 3 测试、集成 `legacy pending` |
| 没有来源时显示未知 | 描述符 `resource:""` 的模块状态为 `pending/source:""`；`SourceDisplay` 与 JS `sourceLabel` 对空/未知来源恒定返回 `未知`（字典文案优先，缺字典时中文兜底） | `TestNoSource_DisplaysUnknown`、JS `module without source shows 未知`、UI 实验模块行来源列显示“未知 / Unknown” |
| 回退恢复保护较新的未合并内容 | 修订号感知的 `MergeProtected`：基线回退 → 校验通过的服务端内容 → 按修订号升序应用本地未合并编辑，较新编辑胜出并标记 `protectedKeys`；存储不被回退/重试清空 | `internal/langpack/merge_test.go`、`web/test/merge.test.js`、`TestLoader_FallbackRecoveryProtectsUnmergedAcrossRetry`、JS 同名测试、jsdom 点击“注入较新未合并译文”后文案被保护 |
| 并发安全 | Loader 互斥保护 epoch/active/inflight；同资源 singleflight；`go test -race ./...` 通过 | `TestConcurrentSwitches_OnlyNewestCommits`、`TestLoader_ConcurrentRetriesAndSwitches_RaceSafe` |

## 快速开始

```bash
go run . -addr 127.0.0.1:8080   # 或 ADDR=:9090 go run .
# 浏览器打开 http://127.0.0.1:8080/
```

页面提供：语言切换（zh-CN / en-US / ja-JP）、清单版本切换（`2026.12.05-v1` / `v2`）、
模块状态表（资源名/版本/状态/来源/尝试次数/单行重试）、Go Mock 控制台（注入 editor
一次失败、panel 持续 404、重置）、本地未合并内容保护面板、原子提交与事件时间线，以及
一个跨所有切换保留内容的页面草稿框。

## 测试

```bash
go test ./...                 # Go 加载器语义 + mock server HTTP 测试（仅标准库）
go test -race ./...           # 并发与数据竞争验证
npm test                      # Node 原生 test runner：web/test/*.test.js（25 项，零依赖）
bash scripts/smoke.sh         # 构建二进制 + 自由端口起服务 + curl 契约 + 14 项真实 HTTP 集成
npm run gen                    # 由 scripts/translations.mjs 重新生成全部夹具与浏览器回退包
```

`npm test` 与 `go test` 均离线通过：Go 侧无第三方依赖（`GOPROXY=off` 亦可），JS 测试只
使用 `node:test` 与内置模块。注意本机 `/tmp` 可能是共享小 tmpfs，`scripts/smoke.sh` 会把
`GOTMPDIR` 指到仓库内 `.tmp/`（已被 `.gitignore` 忽略）。

## 目录结构

```
main.go                         # 入口：go:embed web/ 与 testdata/，启动 mock server
go.mod                          # module langpackloader，go 1.23，无第三方依赖
package.json                    # npm test / npm run gen / npm run smoke
scripts/
  translations.mjs              # 确定性三语翻译表（v1 基线 + v2 覆盖）
  gen-fixtures.mjs              # 生成清单/模块包/回退包/web/js/fallback-data.js
  integration-check.mjs         # 用真实 JS Loader 对运行中的 Go server 做端到端断言
  smoke.sh                      # 构建 + 起服务 + curl + 集成检查
internal/
  langpack/                     # 与传输无关的加载器核心（Go 参考实现）
    types.go                    # Manifest/ModulePack/ModuleState/Snapshot/状态与来源标签
    cache.go                    # 版本命名空间缓存 + InvalidateVersion
    merge.go                    # UnmergedStore + MergeProtected 修订号保护合并
    fetch.go                    # Fetcher 接口、HTTPFetcher、URL 模板、FallbackProvider
    loader.go                   # Loader：清单、epoch、原子提交、RetryFailed/RetryModule
    run.go                      # run/node 调度、依赖闸门、环检测、快照构建、plan 分析
    *_test.go                   # 21 个加载器测试（含 race 场景）
  mockserver/
    server.go                   # 路由、版本信封/响应头、静态托管、回退端点
    faults.go                   # 并发安全故障控制器与请求日志
    server_test.go              # 7 个 HTTP 契约/故障测试
web/
  index.html                    # 工作台页面（所有可见文案均 data-i18n 绑定）
  styles.css                    # 状态徽章与响应式布局
  js/langpack.js                # 加载器核心的 ESM 语义移植（与 Go 对等）
  js/dom-i18n.js                # 只改 data-i18n* 节点的渲染器 + 草稿存储
  js/fallback-data.js           # 生成的浏览器内置本地回退包（勿手改）
  js/app.js                     # 页面接线：语言/版本、表格、Mock 控制台、未合并面板
  test/*.test.js                # 25 个 node:test 测试（加载器/合并/DOM/夹具对账）
testdata/
  packs/manifest.v1.json, manifest.v2.json
  packs/2026.12.05-v{1,2}/<zh-CN|en-US|ja-JP>/<common|editor|panel|reports>.json
  fallback/<zh-CN|en-US|ja-JP>.json
```

## HTTP / Mock 契约

所有语言包响应都带版本标记，便于重复测试：

- `GET /api/manifest[?version=v1|v2|2026.12.05-v1]`
  - 默认返回最新 `2026.12.05-v2`；`version` 同时接受短名 `v1` 与完整版本号。
  - 响应头：`X-LangPack-Version`、`X-LangPack-Manifest`、`X-LangPack-Schema`、
    `X-Resource-Name: manifest.v2.json`、`Cache-Control: no-store`。
  - 清单 `modules[]` 声明 `id / dependsOn / required / resource` 模板；`legacy`
    依赖未发布的 `archive`（演示依赖未解决→待处理），`experimental` 的 `resource`
    为空（演示无来源→未知）。
- `GET /langpack/{manifestVersion}/{lang}/{module}.json`
  - 例：`/langpack/2026.12.05-v2/zh-CN/editor.json`。
  - 响应头 `X-LangPack-Version` 与 body `manifestVersion` 必须等于切换时钉住的清单版本；
    另有 `X-Module-Revision`、`X-Resource-Name`。
  - 缺失资源返回 404 显式信封：`{"ok":false,"error":{"code":"MODULE_NOT_FOUND",
    "resource":"langpack/.../xxx.json","message":"语言模块资源不存在：..."}}`。
- `POST /mock/control`：`{"faults":[{"resource":"zh-CN/editor","failTimes":1},
  {"resource":"zh-CN/panel","missing":true}]}`。`failTimes` 让该资源前 N 次请求返回
  500（默认 code `MODULE_FETCH_FAILED`），随后自动恢复；`missing:true` 持续 404。
  `resource` 接受 `<lang>/<module>` 或完整资源路径。
- `GET /mock/state`：返回当前故障视图与最近 200 条模块请求记录
  （`seq/time/path/resource/outcome/status`），用于断言“重试只打到失败模块”。
- `POST /mock/reset`：清空故障与请求日志。
- `GET /local-fallback/<lang>.json`：提供与浏览器内置包同源的本地回退 JSON
  （响应头 `X-LangPack-Version: local-fallback`）。
- `GET /` 与 `/js/*`、`/styles.css`：`go:embed` 打进二进制的工作台静态资源。

## 加载器状态机与关键不变量

每个语言切换创建一个 `run`，钉住唯一 `manifestVersion`，模块节点状态为：

`pending`（等待依赖/无来源）→ `loading` → `ready`（服务器）/ `cached`（版本缓存）
→ 失败时若有本地回退则 `degraded`（来源 `local-fallback`，仍可重试），否则 `failed`。

- **原子提交**：所有节点结算后，`buildSnapshot` 用本次 run 的节点内容构建全新字典；
  仅当该 run 仍是最新切换（epoch 守卫）时替换 `active` 并同步通知订阅者。旧 run 晚到
  只写缓存，不覆盖新快照。DOM 渲染在单个同步任务内完成，浏览器只会绘制提交后的完整界面。
- **依赖闸门**：`ensure(id)` 先递归确保 `dependsOn`；依赖缺失于清单、处于循环、或停在
  `pending/failed` 时，当前模块保持 `pending` 并记录结构化 code，且不会发起自身请求。
  重试恢复某个依赖后，`retryFailed` 会重新评估其待处理依赖方。
- **重试范围**：`RetryFailed`/`RetryModule` 只对 `degraded/failed` 节点发请求
  （`force` 跳过缓存），成功后用新节点重建快照；成功模块与缓存命中不产生请求。
- **缓存版本**：键为 `version␀lang␀module`；清单版本更新时显式 `InvalidateVersion(old)`
  并发出 `cache-invalidate` 事件，旧模块立即失效。
- **回退合并保护**：模块有效内容统一经 `MergeProtected(本地基线, 基线rev, 远端包, 远端rev,
  未合并编辑)` 计算；未合并编辑带单调修订号，只有比当前获胜修订更新时才覆盖，确保恢复
  过程中较新的未合并内容不被旧回退/旧服务端内容冲掉；`UnmergedStore` 只由用户显式清空。
- **草稿独立**：页面草稿 `#draft` 存于独立 store（可选 localStorage），i18n 渲染器只写
  `textContent/placeholder/title/aria-label`，从不写表单 `value`。

## 设计说明

Go 核心 `internal/langpack` 与浏览器 `web/js/langpack.js` 是同一套语义的双实现，分别由
`go test` 与 `node:test` 覆盖相同场景（原子性、依赖待处理、未知来源、回退资源名、重试
范围、版本失效、未合并保护、并发 epoch）。夹具只有一份事实来源 `scripts/translations.mjs`：
`npm run gen` 生成 Go server 使用的 `testdata/packs`、`testdata/fallback` 以及浏览器内置
`web/js/fallback-data.js`，`web/test/fixtures.test.js` 校验三者与 `index.html`/`app.js`
引用的键完全对账。
