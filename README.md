# 字体加载闪烁检测器（Font Flicker Detector）

检测本地字体从**回退字体切换到最终字体**时的布局位移与可读性变化，区分
**字体缺失 / 加载超时 / 字符缺字**三类诊断，并支持字体策略切换、增量重算、
步骤级追踪与可复现的 Go 超时重发测试端点。

零外部依赖：Go 仅用标准库，前端为原生 ES Module，Node 测试使用内置 `node:test`。

## 目录结构

```
cmd/server/             Go 服务入口（API + 静态页面）
internal/store/         JSON 持久化：资源、测量记录、步骤追踪（含幂等）
internal/handler/       HTTP 处理器：字体服务、故障模拟、超时重发测试端点
web/
  index.html            检测器界面
  js/diagnostics.js     纯逻辑：诊断分类、布局/可读性 diff、增量筛选、汇总
  js/step-runner.js     步骤运行器：超时、成功/失败追踪、重试不重复执行
  js/metrics.js         DOM 盒模型 + Canvas 墨色/缺字度量
  js/detector.js        检测编排：回退→最终双快照、策略切换、增量更新
  js/api-client.js      REST 客户端
  js/app.js             界面控制器
  assets/fonts/         测试字体（DejaVu，对 CJK 自然缺字）
tests/                  node:test 单元与 HTTP 集成测试
```

## 运行

```bash
go run ./cmd/server -addr :8080
# 浏览器打开 http://127.0.0.1:8080
```

环境变量：`FF_ADDR`（监听地址）、`FF_BASE`（项目根目录）、`FF_DATA`（存储文件路径）。

## 测试

```bash
go test ./...                                  # Go 存储与 HTTP 测试
go build -o /tmp/ff-server ./cmd/server        # 集成测试需要服务器二进制
npm test                                       # 20 个 Node 测试（含端到端）
```

## 需求对照

| 需求 | 实现位置 |
| --- | --- |
| 回退→最终字体的布局与可读性变化 | `web/js/detector.js` 双快照；`diagnostics.js` 的 `diffLayout` / `diffReadability` |
| 区分字体缺失、加载超时、字符缺字 | `diagnostics.js#classifyLoad`；缺字由 Canvas 像素签名 + PUA 哨兵判定 |
| 切换字体策略并比较文字位置变化 | 界面策略下拉（block/swap/optional/fallback），测量记录按 `resource/strategy/region` 分键 |
| 三种问题使用不同诊断 | `missing-font`(404)、`timeout`(超时/中断)、`missing-glyph`（覆盖率不足） |
| 切换策略只重算尚未确认结果 | `diagnostics.js#pendingWork` + 测量记录 `confirmed` 标记；后端 `PUT /api/measurements/{id}/confirm` |
| 布局位移与可读性变化分别统计 | `LayoutStats` 与 `ReadabilityStats` 独立结构，汇总亦独立计数 |
| 删除测试字体后保留原测量记录 | 资源为软删除（`active=false` 墓碑），测量表不级联；测试 `TestSoftDeleteRetainsMeasurements` |
| 重复检测同一资源不叠加计时 | 前端 `uniqueRunKey` 去重在途计时器；后端 upsert 同键覆盖，不新增记录 |
| 筛选变化后增量更新只重算受影响区域 | `diagnostics.js#affectedRegions` 基于脏矩形相交；界面“仅重算受影响区域”开关 |
| 失败步骤成功/失败各有可追踪记录，重试不重复执行 | `step-runner.js` 保留完整 history；后端 `/api/steps` 以 `(runId, stepKey)` 幂等去重 |
| Go 测试端点模拟超时重发并带元数据 | `GET /api/test/timeout-retry`：首请求超时、同 `token` 重发成功，返回 attempt、超时窗口、重试预算、幂等键 |

## 故障模拟参数

字体端点 `/api/fonts/{id}/raw` 支持：

- `sim=missing`：返回 404 与 `missing-font` 诊断（也可直接请求不存在的 id）
- `sim=timeout&stallMs=...`：服务端停滞，始终超时
- `sim=jitter&stallMs=...`：首次停滞，第二次同 id 请求正常投递
- `delayMs=...`：可控延迟

测试端点 `/api/test/timeout-retry?token=...&timeoutMs=...[&sim=timeout]`：
首次请求超过窗口，携带相同 `token` 的重发在第 2 次尝试成功，响应包含
`metadata`（端点名、最大尝试次数、超时窗口、幂等键、重试头）与 `result`
（attempt、diagnostic、剩余重试预算、服务器时间）。
