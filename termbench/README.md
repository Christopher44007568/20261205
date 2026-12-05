# 术语冲突裁决台（TermBench）

面向多模块本地化协作的术语冲突裁决服务：把各模块对同一源术语的**定义、候选译法、适用语境与证据**并列展示，
支持按领域 / 语言 / 状态筛选，记录最终采用的术语与完整操作流水。Go 编写数据服务，内嵌单页 Web 控制台。

## 核心规则

- **同名不同义必须分开**：同一源术语按领域/语义拆成独立概念（如电商 `order`=订单 与金融 `order`=支付指令），独立裁决互不影响。
- **定义并列展示**：每个模块的术语定义、现行译法、版本号并列呈现，任何模块都不能覆盖其他模块的定义。
- **候选译法保留上下文**：每个候选都带领域、语境、证据、来源模块与提交人。
- **裁决不静默下发**：裁决只生成各模块的 `pending` 采纳单，模块译法保持不变，必须由模块显式「采纳」后才改写。
- **模块更新触发待复核**：已采纳裁决的模块更新术语后，采纳单转为 `superseded`，概念在列表中进入「待复核」。
- **撤回可追溯**：撤回裁决后已采纳模块恢复旧译法（`reverted`），裁决理由、操作者、完整流水仍可查看。
- **失败不伪装**：裁决是显式五步流水线，任一步失败都返回 `422` 与失败步骤；持久化阶段后的失败落 `failed` 记录，绝不返回伪造的完整结果。

## 裁决流水线

1. `validate_concept` 校验概念存在
2. `validate_candidate` 校验候选译法归属
3. `check_conflict` 冲突检查（已裁决须先撤回）
4. `persist_decision` 持久化裁决
5. `notify_modules` 通知模块（仅生成待采纳单）

请求体传 `failStep` 可在指定步骤注入故障，用于验证失败处理。

## 运行

```bash
cd termbench
go run ./cmd/server              # 默认 :8080，可用 TERMBENCH_ADDR 改地址
# 浏览器打开 http://localhost:8080
```

测试：

```bash
go test ./...
```

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/conflicts?domain=&language=&status=&keyword=` | 冲突分组列表，支持筛选 |
| GET | `/api/concepts/{id}` | 概念详情：并列定义、候选、裁决、采纳单、流水、样例 |
| POST | `/api/concepts/{id}/decide` | 发起裁决（可带 `failStep` 注入失败） |
| POST | `/api/concepts/{id}/withdraw` | 撤回裁决，模块恢复旧译法 |
| POST | `/api/concepts/{id}/adoptions` | 模块显式采纳裁决译法 |
| PUT | `/api/concepts/{id}/module-terms` | 模块登记/更新术语（更新触发待复核） |
| POST | `/api/concepts/{id}/candidates` | 追加候选译法 |
| GET | `/api/samples?bizId=&scenario=` | 按业务标识返回样例，可切换场景 |
| GET | `/api/meta` | 筛选项与流水线步骤 |

失败响应示例（HTTP 422）：

```json
{"ok": false, "error": "裁决流程在步骤 notify_modules 失败：……", "failedStep": "notify_modules"}
```

## 目录结构

```
termbench/
├── cmd/server          # 入口，内嵌 web 静态资源
├── internal/store      # 带锁内存存储与聚合查询
├── internal/service    # 裁决五步流水线与失败注入
├── internal/httpapi    # REST 处理器
├── internal/seed       # 演示种子数据
└── web                 # 单页控制台（原生 HTML/CSS/JS）
```
