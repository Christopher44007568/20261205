# 语言资源包校验器（l10ncheck）

比较基准语言资源包与多个 JSON 资源包，检查缺失键、多余键、重命名键、
消息变量差异和 ICU 复数分类错误。Go 同时提供校验引擎与本地 HTTP 服务，
前端为无构建步骤的原生 HTML/CSS/JS。

## 功能与设计约束

- **按包隔离语法错误**：单个资源包 JSON 语法错误只标记该包，不中断其他包解析。
- **重命名与增删分开**：值完全一致的一对一键变化识别为重命名，独立于缺失键/多余键展示。
- **变量差异双向报告**：对共有键比较 ICU 变量集合，分别列出缺少变量与多余变量。
- **复数分类只报告不自动修复**：报告与基准的分类差异，并校验目标语言 CLDR 允许分类，
  绝不按字符串替换自动“修复”。
- **失败不画成功**：请求级失败返回显式错误结构（`ok:false` + code + message），
  前端显示错误横幅且不渲染成功/混合结果。
- **局部重校验**：修复一个文件后只重算该包报告与总体汇总，其他包结果不变。
- **审计与草稿隔离**：HTTP 服务记录请求来源（环形缓冲），校验路径不读写用户草稿；
  草稿只能通过 `/api/drafts` 显式存取。

## 目录结构

- `internal/locale/`：纯函数校验引擎（解析、ICU 扫描、复数规则、比较、汇总）
- `internal/server/`：HTTP 路由、请求来源审计、草稿存储
- `cmd/l10ncheck/`：服务入口
- `web/`：静态前端（`app.domtest.mjs` 为零依赖 DOM 桩测试）
- `testdata/`：本地与冒烟测试用资源包（含一个故意损坏的 `broken.json`）
- `scripts/smoke.sh`：端到端冒烟脚本

## 运行

```bash
go run ./cmd/l10ncheck -addr :8080 -web web
# 浏览器打开 http://127.0.0.1:8080/
```

## 测试

```bash
go test ./...              # Go 引擎与服务单元/集成测试
node web/app.domtest.mjs   # 前端渲染与失败处理桩测试（无需浏览器）
bash scripts/smoke.sh      # 启动真实 HTTP 服务的端到端冒烟
```

## HTTP 接口

- `POST /api/validate`：完整比较，请求体见 `locale.CompareRequest`
- `POST /api/recheck`：只重新校验单个资源包
- `GET|PUT|DELETE /api/drafts`：显式草稿读写（校验接口不触碰）
- `GET /api/audit`：请求来源审计记录（只读）
- `GET /api/health`：健康检查
