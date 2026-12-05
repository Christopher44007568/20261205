# 本地化无障碍播报台（Localized Accessibility Announcer）

为保存、错误、筛选和大批量操作生成按语言与 CLDR 复数规则变化的屏幕阅读器消息，
并在快速连续操作时合并播报，避免“播报洪水”。前端为零依赖原生 ESM，
本地测试由 Go 接口模拟器提供可复现样例，前后端通过 golden 样例逐字对账。

## 目录结构

```
backend/
  cmd/server/main.go          HTTP 模拟器 + 静态托管
  internal/plural/            CLDR 复数规则（en/zh/pl）
  internal/i18n/              消息目录与 ICU 风格 plural 格式化器
  internal/simulator/         确定性批次模拟器（每 3 条失败 1 条）
  internal/golden/            可复现样例生成与落盘校验
  testdata/golden.json        对账基准（由测试生成并校验）
web/
  js/plural.js                与 Go 对齐的复数规则
  js/catalog.js, i18n.js      消息目录与格式化器
  js/announcer.js             播报器：合并、优先级、去重、暂停/恢复、语言切换
  js/live-region.js           ARIA polite/assertive 双 live region
  js/batch-renderer.js        离屏构建 + 单次原子替换，失败不留残缺布局
  js/app.js, api-client.js    演示页面与模拟器客户端
  test/                       node:test 单元与对账测试
scripts/reconcile.mjs        对运行中的模拟器做 HTTP 对账
```

## 需求与实现对照

- 按语言和复数变化的消息：`backend/internal/i18n` 与 `web/js/i18n.js`，
  支持 `one/few/many/other`（en、zh、pl），`#` 占位符取复数变量原值。
- 连续 20 次更新只播报合并后最终状态：`AccessibilityAnnouncer` 按 key 合并待播条目，
  去抖窗口内只保留最后状态；达到 `rapidLimit`（默认 20）立即冲刷一次最终状态
  （见 `web/test/announcer.test.js` 的两个 rapid 测试）。
- 切换页面语言后使用新语言：`setLocale()` 取消待播定时器，保留 messageId + 参数，
  冲刷时按新 locale 重新渲染；之后的新消息直接使用新语言。
- 页面隐藏 / 语言切换时暂停未播出消息，恢复后只用当前语言播报最终状态：
  `setVisible(false)` 取消定时器但保留合并态；`setVisible(true)` 冲刷一次。
- 错误不能被普通保存消息覆盖：同 key 下 ERROR 优先级条目拒绝被 NORMAL 条目替换，
  冲刷时错误优先并写入 assertive live region。
- 关闭播报不改变业务操作：`setEnabled(false)` 只清空播报队列，按钮的业务回调照常执行。
- 同批失败重试不重复播报旧摘要：去重签名由 locale/messageId/参数/batchId 构成，
  刻意排除 `retryToken` 与序号；最终状态不变则抑制，状态变化才播报。
- Go 模拟器给出可复现样例：失败规则为索引 `i % 3 == 2`，无随机数；
  `GET /api/samples` 返回 golden 集合，`backend/testdata/golden.json` 为落盘基准。
- 中途失败不留残缺布局：`renderBatchList` 全程操作离屏 DocumentFragment，
  任一记录 transform 抛错则不触碰真实列表，成功后才 `replaceChildren` 单次替换。

## HTTP 接口

- `GET /api/health` 健康检查
- `GET /api/locales` 支持的语言列表
- `GET /api/samples` 可复现 golden 样例（消息渲染 + 确定性批次结果）
- `GET /api/messages?locale=pl&messageId=filter.applied&count=23` 单条消息渲染
- `POST /api/simulate/batch` 批次模拟，返回统计、失败明细与本地化播报文案

## 运行与测试

```bash
# 后端测试（含 golden 落盘校验）与构建
cd backend && go test ./... && make build

# 启动模拟器与演示页（默认 127.0.0.1:8080）
make server

# 前端单元测试 + 前后端 golden 对账
cd .. && npm test

# 对运行中的模拟器做实时 HTTP 对账
node scripts/reconcile.mjs http://127.0.0.1:8080

# golden 样例需要更新时（改动目录或规则后）
cd backend && make golden && go test ./...
```

## 对账机制

Go 与 JavaScript 共用同一套 messageId、模板结构与复数规则。
`web/test/reconcile.test.js` 逐条比对 `golden.json` 中所有渲染结果；
`scripts/reconcile.mjs` 额外支持对运行实例做实时比对，任一字节不一致即退出码 1。
