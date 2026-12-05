# 遗留语言代码迁移向导

纯本地运行的遗留语言代码迁移模块：Go 后端进程 + 原生 Web 向导，无外部网络依赖。
旧 locale 标识、地区别名、资源文件名和已保存用户偏好分四类独立映射；执行前列出
无法自动迁移的项目，执行时以单一事务提交，失败整批回滚。Go 样例接口在模块内下发
固定、可预测的模拟值，可在本地反复重试。

## 运行

```bash
go run . -addr 127.0.0.1:18023
# 浏览器打开 http://127.0.0.1:18023
```

所有 API 响应使用统一信封：

```json
{"service":"遗留语言代码迁移模块","version":"1.0.0","apiVersion":"v1","data":{...}}
```

错误响应同时携带 `error.code / message / retryable / details`。

## 目录

| 路径 | 说明 |
| --- | --- |
| `internal/migration` | 领域模型、固定样例清单、预检、原子执行、确认锁定、旧入口守卫 |
| `internal/server` | HTTP 路由、统一信封、样例接口、延迟响应演练 |
| `web/js` | API 客户端、响应历史仓库、向导渲染与交互 |
| `web/index.html` `web/styles.css` | 本地静态界面 |
| `test/ui-smoke.mjs` | 无浏览器环境下的 DOM 冒烟测试（连接真实 Go 服务） |

## 核心行为

- **四类独立映射**：`locale`、`region`、`resource`、`preference` 各自列表、
  各自计数；资源文件名还会检测目标文件名冲突。
- **执行前预检**：固定样例共 24 项，其中 6 项无法自动迁移。向导在执行按钮前
  单独列出原因、旧值和可选建议；未补齐全部目标时事务不会启动。
- **取消零改动**：`POST /api/v1/migration/cancel` 只写取消运行记录，不修改
  任何资源或偏好；界面回到扫描步骤并保留 revision。
- **原子执行**：服务端先在完整替换快照上校验四类映射，全部通过才一次性交换
  `Categories` 并递增 revision。注入失败时返回 `422 partial_failure`，
  `committed=false / rolled_back=true`，失败项进入独立清单，可 `attempt 2` 重试。
- **确认锁定**：`POST /api/v1/migration/confirm` 将完成结果绑定到
  `confirmed_run_id`。之后其他 run 的确认返回 `409 confirmation_locked`；
  旧 revision 的执行返回 `409 stale_revision`。
- **旧入口守卫**：新代码生效后，`GET/POST /api/v1/legacy/entry` 只返回
  `migration_required` 迁移提示，不包含旧 locale、地区、资源内容或混合偏好。
- **响应历史**：前端每次迁移操作带单调 `seq`。新操作开始时旧响应标记“已归档”；
  迟到的执行/确认/演练响应只进入历史，不能覆盖当前确认。
- **可预测样例**：`GET /api/v1/migration/sample` 使用固定种子
  `lc-mig-20261205-v1`，相同 `attempt/scenario` 返回相同签名；
  `POST /api/v1/migration/sample/retry` 可校验签名是否与上次一致。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/migration/state` | 当前快照、四类映射、counts、旧入口守卫、运行历史 |
| GET/POST | `/api/v1/migration/plan` | 预检；POST 可携带人工 `overrides` |
| POST | `/api/v1/migration/execute` | 原子执行；`inject_failure` 可触发一次可重试失败 |
| POST | `/api/v1/migration/confirm` | 锁定确认；拒绝迟到/其他 run |
| POST | `/api/v1/migration/cancel` | 取消且保持原资源与偏好 |
| GET | `/api/v1/migration/history` | 服务端运行记录 |
| GET | `/api/v1/migration/sample` | 固定模拟值与签名 |
| POST | `/api/v1/migration/sample/retry` | 样例接口重试并校验签名一致性 |
| GET | `/api/v1/migration/echo?delay_ms=` | 延迟响应演练，仅用于前端迟到归档演示 |
| GET/POST | `/api/v1/legacy/entry` | 旧入口读取/写入；迁移后仅提示 |

## 演示路径

1. 打开向导，查看四类来源与 6 项无法自动迁移清单。
2. 点击“建议”填入人工目标，直到“执行原子迁移”可用。
3. 直接执行会成功提交；点击“演练失败回滚”则首次注入 2 项模拟失败，
   展示 `revision` 未变化、失败项单独清单，再点“重试失败项”成功。
4. 确认迁移结果，右侧旧入口守卫变为“已锁定”。
5. 点击“演练迟到响应”，1.6 秒后的状态响应只进入历史，确认结果保持不变。
6. “重置本地演示”可恢复旧代码基线并重复验证。

## 测试

```bash
go test ./...

# 启动临时服务并跑完整 UI 冒烟测试
./scripts/smoke.sh

# 或对已启动服务单独执行
MIGRATION_URL=http://127.0.0.1:18023 node test/ui-smoke.mjs
```

Go 测试覆盖预检、原子回滚/重试、确认锁定、取消零改动、旧入口守卫和样例签名；
UI 冒烟测试使用轻量 DOM 桩驱动真实前端模块与真实 Go API，覆盖完整四步流程。
