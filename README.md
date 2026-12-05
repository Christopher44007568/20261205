# 屏幕方向适配器 · 本地演示页 + 屏幕方向响应控制器（Go）

一个只服务于本地演示页面的屏幕方向适配器：在竖屏/横屏切换时重新安排
**控制区、画布、文字说明**三个区域；Go 语言实现的「屏幕方向响应控制器」
（`ScreenOrientationResponseController`）返回确定性的受控样例，并提供批量
归档、确认决定不可推翻、操作日志溯源还原等可重复验证能力。

## 一键验证（推荐）

```bash
bash scripts/verify.sh
```

该脚本依次执行：`go vet`、`go test ./...`（含分类、日志还原、批量归档、
确认不可变、HTTP 端到端）、Node 测试（适配器核心 6 项 + DOM 接线 4 项，
无第三方依赖）、构建控制器、启动临时服务并运行 `scripts/smoke_api.py`
的 50 项 HTTP 冒烟断言。全部通过会打印 `VERIFY OK`。

## 本地运行

```bash
go run ./cmd/orientation-controller --addr 127.0.0.1:18765 --data-dir data
```

然后浏览器打开 <http://127.0.0.1:18765/>（默认端口 18765，可用 `--addr` 覆盖）：

- 页面顶部显示控制器连接状态与**方向来源徽章**（绿色=Orientation API，
  琥珀色=尺寸候选及具体降级原因）。
- 控制区可点击 8 个**受控样例**回放（由 Go 控制器返回，页面用同一套规则
  本地复算并显示“本地复算一致 ✓”）。
- 勾选「模拟浏览器不支持方向 API」「模拟系统旋转锁定」可在任意桌面浏览器
  重复验证降级路径；「触发一次旋转切换」用交换视口+翻转 orientation.type
  的方式演示完整旋转过渡。
- 三步流程 + 文字输入用于验证**旋转期间步骤与输入保留**；画布点击标注、
  尺寸读数用于验证**恢复后重新测量坐标**。
- 底部「控制器实验台」可一键演示：批量 4 条记录 → 确认 → 再次批量
  （旧结果归档、已确认决定不被推翻）→ 制造出错并移除来源样例 →
  从操作日志还原输入版本与出错位置 → 刷新日志/重置。

仅构建二进制：`go build -o orientation-controller ./cmd/orientation-controller`
（页面资产通过 `go:embed` 打进二进制，单文件即可运行）。

## 目录结构

```
cmd/orientation-controller/main.go      # 服务入口（标志、优雅关闭）
internal/orientation/
  model.go                             # 领域类型：观测/决策/样例/日志/归档/决定
  classify.go                         # 分类策略、来源文案、输入版本哈希、出错位置
  samples.go                           # go:embed 加载受控样例夹具
  testdata/samples.json                # Go 与 Node 共用的 8 个受控样例事实源
  log.go                               # 追加式操作日志（可选 JSONL 持久化）
  controller.go                        # 屏幕方向响应控制器：样例/评估/移除
  batch.go                             # 批量处理、旧结果归档、确认冻结、日志还原、重置
  server.go                            # HTTP 路由、JSON 错误映射、请求日志、静态资源
  *_test.go                            # Go 单元/HTTP 测试
web/
  index.html                           # 本地演示页（控制区/画布/文字说明/实验台）
  styles.css                           # 竖屏堆叠 / 横屏双栏响应式布局
  orientation-core.js                  # 纯逻辑适配器核心（UMD，可 Node 测试）
  app.js                               # DOM 装配与控制器实验台
  embed.go                            # go:embed 页面资产
scripts/
  verify.sh                            # 一键全量验证
  verify-adapter.mjs                   # 适配器核心 Node 测试
  verify-page-dom.mjs                  # app.js DOM 桩集成测试
  smoke_api.py                         # 50 项 HTTP 端到端冒烟（Python 标准库）
data/                                  # 运行时 JSONL 日志目录（git 忽略）
```

## 方向判定与降级策略

判定规则在 Go（`classify.go` 的 `Classify`）与 JS（`orientation-core.js`
的 `classifyObservation`）中一一对应，并由 `samples.json` 的 `expected`
预言机双向校验：

1. `apiSupported && !locked && orientation.type` 可识别 → 以 Screen
   Orientation API 为权威来源（`orientation-api`）。
2. 浏览器不支持方向 API → 用视口宽高比尺寸候选，来源标注
   `size-fallback / api-unsupported`，文案明确说明。
3. 系统旋转锁定 → 忽略 API 报告的陈旧方向，改用尺寸候选，来源标注
   `size-fallback / rotation-locked`（受控样例 `sample-rotation-locked`
   刻意让 API 仍报 `portrait-primary`、视口为 844×390）。
4. API 存在但无有效类型 / 纯 resize → 尺寸候选（`size-change`）；任何
   尺寸变化都触发重新测量，方向未跨阈值也刷新画布坐标。

旋转过渡由适配器状态机加忙锁：过渡期间重复触发返回 `rotation-busy`
并计数丢弃，相关按钮/样例芯片禁用并显示遮罩；当前步骤（`step`）与输入
文本（`note`）保存在适配器状态中，布局重排只切换 CSS 类与画布尺寸，
不重建表单。过渡结束后宿主钩子先切换布局类、强制回流，再读取
`getBoundingClientRect()`/`clientWidth` 计算新的画布后备尺寸；指针坐标
每次事件都用**当次新鲜 rect** 换算，标注点以归一化坐标存储后按新度量
重绘，杜绝沿用锁定期间旧坐标。
## HTTP API（控制器前缀 `/api`）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 控制器健康检查与中文名 |
| GET | `/api/meta` | 策略、来源文案、工作流说明 |
| GET | `/api/orientation/samples` | 返回 8 个确定性受控样例（含观测与期望判定、输入版本） |
| GET | `/api/orientation/samples/{id}` | 单个样例 |
| DELETE | `/api/orientation/samples/{id}` | 移除来源对象（写入操作日志） |
| POST | `/api/orientation/evaluate` | 单条屏幕方向响应：校验→分类→记日志，返回 `Response` |
| POST | `/api/orientation/batch` | 批量处理多条记录；旧结果归档、已确认记录拦截 |
| POST | `/api/orientation/decisions/{id}/confirm` | 冻结确认决定（幂等） |
| GET | `/api/orientation/decisions` | 已确认决定列表 |
| GET | `/api/orientation/records` | 当前结果记录 |
| GET | `/api/orientation/archive` | 旧结果归档快照 |
| GET | `/api/orientation/logs?recordId=` | 追加式操作日志 |
| GET | `/api/orientation/logs/reconstruct?recordId=` | 来源移除后还原输入版本与出错位置 |
| POST | `/api/orientation/reset` | 恢复种子状态（可重复验证） |

典型溯源链路（`scripts/smoke_api.py` 自动执行）：

```text
POST /evaluate {recordId:"rec-smoke-error", observation:{sampleId:"sample-removal-probe",
  viewport:{width:0,height:844}}}  -> 400 INVALID_VIEWPORT，error.location 指向 classify.go
DELETE /samples/sample-removal-probe                             -> 200，随后 GET 样例 404
GET /logs/reconstruct?recordId=rec-smoke-error                   -> 还原 inputVersion(sha256)
                                                                   与 errorLocation
POST /batch（4 条固定记录） -> POST /decisions/rec-portrait-api/confirm
POST /batch（同样记录再次提交） -> rec-portrait-api blocked 且确认版本不变；
                                   其余 3 条旧结果进入 archive
```

操作日志每条记录包含 `seq / action / recordId / sampleId / inputVersion`
（输入的规范 JSON 的 sha256）以及失败时的 `errorCode / errorStage /
errorField / errorLocation`（由 `runtime.Caller` 捕获真实 `file:line`）。
日志可选持久化到 `--data-dir/operation-log.jsonl`，重启自动加载。

## 需求实现映射

| 任务要求 | 实现位置 | 可重复验证 |
| --- | --- | --- |
| 只针对本地演示页面的方向适配器 | `web/orientation-core.js`、`web/app.js`、`web/index.html` | `verify-page-dom.mjs` |
| 横竖屏重排控制区/画布/文字说明 | `web/styles.css`（`data-direction` 网格区域）、`app.js` `renderDecision` | DOM 测试回放横屏样例断言布局类与文案 |
| Go 响应服务“屏幕方向响应控制器”返回受控样例 | `internal/orientation/controller.go`、`samples.go`、`server.go` | `go test`、`smoke_api.py` 50 项 |
| 旋转锁定 / API 不支持 / 尺寸变化降级 | `classify.go` `Classify`；夹具 4/5/6/7 号样例；页面两个模拟开关 | Go 表驱动测试、Node 6 项、冒烟断言来源文案 |
| 降级时以尺寸变化为候选并明确来源 | `SourceLabel`（Go/JS 同文案）、页面来源徽章/说明框 | 测试断言 `sourceReason` 与中文标签 |
| 旋转期间禁止重复操作 | `orientation-core.js` `createAdapter` 忙锁；`app.js` `setBusyUI` 禁用控件+遮罩 | Node 并发双触发测试（一接受一拒绝） |
| 当前步骤与输入内容保留 | 适配器 `state.step/note`；`app.js` 步骤/输入事件只更新状态不重建 DOM | DOM 测试旋转后断言步骤 2 与 10 字输入 |
| 恢复方向后重新测量、不沿用旧坐标 | `app.js` 测量钩子先切类再回流再测；`measureCanvas`；`mapPointerToCanvas` 用事件新鲜 rect | Node 坐标映射测试（新旧 rect 结果不同）；DOM 测试断言画布后备尺寸 |
| 移除来源对象后日志还原输入版本与出错位置 | `batch.go` `Reconstruct`、`log.go`、`server.go` reconstruct 路由 | `TestReconstructAfterSourceRemoval`、HTTP 测试、冒烟第 33–36 项 |
| 批量多条记录、旧结果归档 | `batch.go` `Batch` + `ArchiveEntry` | `TestBatchArchiveAndConfirmedDecisionImmutability` |
| 后续变更不得推翻已确认决定 | `DecisionRecord` 冻结 + `decisions` 映射 + 批量 blocked 分支 + 确认幂等 | 同上测试与冒烟“已确认记录被拦截” |
| 可重复验证 | `scripts/verify.sh` + reset 端点 + 确定性夹具/哈希 | 一条命令全量绿灯 |

## 测试说明

- `go test ./... -count=1`：8 个受控样例与 Go 分类器一致性、策略表驱动、
  输入校验位置、输入版本确定性、评估日志、移除后还原、批量归档与确认
  不可变、批内错误隔离、重置、JSONL 持久化重开、HTTP 路由与嵌入页面。
- `node --test scripts/verify-adapter.mjs`：同一份 `samples.json` 的
  跨语言判定一致、边界分类、忙锁并发、状态保留、新鲜坐标映射、DPR 度量。
- `node --test scripts/verify-page-dom.mjs`：VM + 轻量 DOM 桩加载真实
  `app.js`，覆盖启动布局、样例回放与交叉校验、画布测量、步骤/输入保留、
  实验台批量与溯源按钮链路。
- `python3 scripts/smoke_api.py <base-url>`：对运行中的服务做 50 项断言。

环境要求：Go 1.23+（仅标准库，无第三方模块）、Node 18+（内置 test
runner）、Python 3（冒烟脚本仅标准库）。无需外网或浏览器。
