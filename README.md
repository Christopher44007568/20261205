# 用户语言偏好继承器（Language Preference Inheritor）

纯本地运行的用户语言偏好继承模块：Go 标准库后端 + 原生 Web 工作台，零第三方运行时依赖、无外部网络。把**匿名会话**、**设备区域**、**本地账户**三个来源的语言选择归并为最终语言；地区变体冲突、无效代码、过期设置逐项处理；旧设置迁移采用 staged 原子提交，部分失败整批回滚、新旧偏好不混用；后台数据写回后重试继承始终绑定当前版本的新任务。账户资料与多语言资源均以 JSON 保存在本地 `data/` 目录。

## 运行

```bash
go run . -addr 127.0.0.1:18016
# 浏览器打开 http://127.0.0.1:18016
```

参数：`-addr`（环境变量 `LANG_INHERIT_ADDR`，默认 `127.0.0.1:18016`）、`-data-dir`（`LANG_INHERIT_DATA`，默认 `data`）。

验证：

```bash
go test ./...
./scripts/smoke.sh
# smoke.sh = go build + test/api-smoke.mjs（25 组契约检查）+ 可选 test/ui-playwright.mjs（9 步浏览器冒烟）
```

也可对已启动服务单独运行：`BASE_URL=http://127.0.0.1:18016 node test/api-smoke.mjs`；浏览器冒烟 `node test/ui-playwright.mjs`（用 `PLAYWRIGHT_CHROME` 指定 chromium）。

## 统一响应信封

所有 API 返回 `{"service","version","apiVersion","data","error"}`；错误响应的 `error` 携带 `code / message / retryable / details`，例如 `409 stale_task_binding`、`422 partial_failure`、`400 unknown_scenario`。

## 约定字段与场景切换（Go 测试端点）

`GET /api/v1/inherit/sample?scenario=<name>` 输出完整继承契约 `Report`（`contract=user-language-preference-inheritance`、`contract_rev=v1`），并在 `contract_fields` 中给出字段说明；不带 `scenario` 时返回场景目录与契约描述。支持 `POST /api/v1/inherit/sample`（body 可带 `resolutions / simulate_migration / inject_failures`），以及别名 `GET /api/v1/inherit/preview`、`GET /api/v1/test/language-inheritance`。

六个固定场景锚定同一时钟（`2026-12-05T12:00:00+08:00`），结果可重复：

| scenario | 覆盖点 |
| --- | --- |
| `all-agree` | 三源一致 → `final.code=zh-CN`，`conflicts=0` |
| `variant-conflict` | `cf-locale-zh`（zh-CN/zh-TW/zh-HK）与 `cf-fallback-en`（en-US/en-GB/en）两个地区变体冲突，逐项确认后得到 zh-TW / en-GB |
| `invalid-code` | 设备 `xx-YY`、旧设置 `zh_CN#` 标记无效并排除，其余来源仍归并出 zh-CN |
| `expired-setting` | 匿名会话 zh-TW 与旧设置 en_US 已过期，不参与最终语言 |
| `migration-partial` | 5 条旧设置中 1 无效、1 过期、2 条注入写入失败 → `committed=false / rolled_back=true / failed_count=2` |
| `mixed` | 工作台默认综合场景：两个冲突字段 + 无效/过期旧设置 + 可注入迁移失败 |

报告关键字段：`sources[]`（保留 `source/source_label/record_id/raw_code/normalized_code/valid/status/included`）、`issues[]`、`conflicts[]`（`id/item_key/field/kind/options[].source/resolution/status`）、`final`（`code/display_name/basis/resolved_fields/pending_conflicts/can_write_back`）、`migration`、`migration_plan`、`migration_history[]`、`legacy_guard`、`task`、`retry_binding`、`store_version`。

## 核心行为与不变量

- **来源分别保留**：`anonymous_session`（匿名会话）、`device_region`（设备区域）、`account`（本地账户）始终独立出现在 `sources` 与每个冲突选项上；界面用三张来源卡与候选项的“来源”标签呈现。
- **冲突字段逐项确认**：冲突按字段生成稳定 ID（`cf-locale-zh`、`cf-fallback-en` 等），每个字段独立调用 `/resolve` 确认、可改选；全部字段确认后 `final.can_write_back=true`。
- **无效代码 / 过期设置逐项处理**：无法归一的代码（如 `xx-YY`、`zh--CN`、`zh_CN#`）标记 `invalid` 并生成 issue 与建议修正；超过 `expires_at` 的记录标记 `expired`；两类项均 `included=false`，不参与最终语言。旧别名（`zh_cn`、`zh-Hant-TW`、`en_US`、`cn`、`us` 等）经本地别名表归一到规范代码并标注 `alias_used`。
- **任务绑定当前版本**：`POST /inherit/run` 创建绑定当前 `store_version` 的任务；`POST /preferences/writeback` 校验任务版本，旧任务写回返回 `409 stale_task_binding`（含 `current_version` 与重试端点）；`POST /inherit/retry` 永远创建**新任务**并绑定**当前版本**——响应中 `task.task_id` 变化、`task.version == store_version`，`retry_binding.rebound=true` 并记录 `previous_task_id/previous_version/current_version`。
- **后台写回**：写回把最终语言原子写入 `data/accounts.json`（账户资料）与 `data/runtime-state.json`（当前偏好、逐项确认、写回审计、任务、迁移历史），`store_version` 单调递增。
- **部分迁移失败不混用**：迁移先分类（`ready/invalid/expired`），在 staged 结果上逐项应用；任一注入/写入失败即返回 `422 partial_failure`，`committed=false / rolled_back=true`，不写任何偏好或旧设置；当前 `current_preference` 与版本保持不变，失败项进入 `failed_items` 可重试。
- **重试迁移绑定新任务**：`POST /migration/retry` 以新的 `migration_retry` 任务重跑未提交批次（旧失败批次已回滚、仍待迁移）；成功后一次性提交并把版本 +1。
- **旧设置只进历史**：迁移成功后整批旧设置置为 `archived`，连同完整载荷写入 `migration_history`；`legacy_guard.status=archived_to_history`、`overrides_new_value=false`，此后归并只读三个活跃来源与新账户偏好，归档记录不再覆盖新值。若用户已显式写回（`source=user_confirmation`），迁移成功也保留该新值，历史 `new_language` 取当前值。
- **多语言资源本地化**：`data/i18n/` 下 6 个 JSON 资源包由 `/api/v1/i18n/bundle` 下发，工作台顶栏切换界面语言时即时加载，全程无网络。

## API 一览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查、契约名与当前存储版本 |
| GET | `/api/v1/inherit/state` | 本地实时归并报告（只读，不建任务） |
| POST | `/api/v1/inherit/run` | 重新归并，创建绑定当前版本的任务 |
| POST | `/api/v1/inherit/retry` | 重试继承：创建当前版本的新任务并返回 `retry_binding` |
| POST | `/api/v1/inherit/resolve` | 逐项确认一个冲突字段 `{item_key,value,source}` |
| POST | `/api/v1/inherit/reset` | 恢复种子基线并清空运行态 |
| GET | `/api/v1/inherit/scenarios` | 场景目录 |
| GET/POST | `/api/v1/inherit/sample` | Go 测试端点：约定字段报告 + 场景切换 |
| GET | `/api/v1/inherit/preview`、`/api/v1/test/language-inheritance` | 测试端点别名 |
| POST | `/api/v1/preferences/writeback` | 确认结果写回本地账户资料，版本 +1 |
| GET | `/api/v1/migration/plan` | 旧设置逐项分类预检 |
| POST | `/api/v1/migration/run` | 执行迁移；`inject_failures` 可触发可重试部分失败 |
| POST | `/api/v1/migration/retry` | 重试失败迁移（新任务绑定当前版本） |
| GET | `/api/v1/tasks` | 任务、写回审计与迁移历史 |
| GET | `/api/v1/i18n/languages` | 支持语言与本地资源清单 |
| GET | `/api/v1/i18n/bundle?lang=` | 本地多语言资源包 |
| GET | `/`、`/js/*`、`/styles.css`、`/favicon.svg` | 内嵌原生 Web 工作台 |

## 目录

| 路径 | 说明 |
| --- | --- |
| `main.go` | 入口：flag 解析、`//go:embed web`、启动 HTTP 服务 |
| `internal/locale` | 语言注册表、旧别名归一、BCP47 风格解析、地区变体判定与书写方向 |
| `internal/inherit` | 领域模型、确定性场景种子、归并引擎、迁移/原子提交、JSON 文件存储、版本任务绑定、样例报告 |
| `internal/server` | 路由、统一信封、全部 HTTP 处理器 |
| `web/` | 原生 ESM 工作台：`index.html`、`styles.css`、`js/{api,i18n,format,render,actions,main}.js` |
| `data/` | 本地账户 `accounts.json`、`anonymous_sessions.json`、`device_regions.json`、`legacy_settings.json` 与 `i18n/` 资源包；`runtime-state.json` 运行时自动生成（已 gitignore） |
| `test/api-smoke.mjs` | 零依赖 HTTP 契约冒烟（25 个检查组） |
| `test/ui-playwright.mjs` | Playwright 真实浏览器九步流程冒烟 |
| `scripts/smoke.sh` | 构建服务 → API 冒烟 → 检测到 playwright 时跑 UI 冒烟 |

## 演示路径

1. 启动后打开页面：绑定条显示 `存储版本 v1` 与启动时创建的 `task-* @ v1`；三张来源卡分别显示匿名会话 `zh-TW`、设备区域 `zh-HK`、本地账户 `zh-CN`。
2. 在“冲突字段逐项确认”中点击 `cf-locale-zh` 的 **zh-TW（匿名会话）**，再点击 `cf-fallback-en` 的 **en-GB**；最终语言变为 `繁體中文（台灣） / zh-TW`，写回按钮启用。
3. 点击“确认全部并写回后台”：绿色横幅显示 `zh-TW · v1 → v2 · data/accounts.json 已更新`，绑定条显示 `存储版本 v2`，而当前任务仍是写回时绑定的旧 `T1@v1`。
4. 点击“写回后重试继承”：绑定条出现绿色 rebound 信息与新任务 `task-* @ v2`，任务面板出现 `inheritance_retry`，旧任务标记为 `superseded`。
5. 迁移面板点击“演练部分失败”：出现 422 红色横幅（`committed=false / rolled_back=true / failed=2`），当前偏好保持；“重试失败迁移”按钮启用，点击后成功，5 条旧设置进入历史归档，`legacy_guard` 变为 `archived_to_history`。想独立观察 v1→v2 不变量，可先“重置本地演示”再演练。
6. 右侧“Go 测试端点 · 场景切换”点击任意场景，下方深色契约 JSON 实时输出约定字段；命令行验证：`curl 'http://127.0.0.1:18016/api/v1/inherit/sample?scenario=migration-partial'`。
7. 顶栏切换界面语言（简体/繁中/英文 US/UK/日文/香港繁中），文案来自 `data/i18n/*.json`。
8. “重置本地演示”恢复种子基线并清空任务、确认项与历史。

## 测试

```bash
go test ./...
./scripts/smoke.sh
```

Go 测试覆盖：别名与无效代码归一、地区变体识别、六个场景契约、逐项确认解锁写回、旧任务写回 `409 stale_task_binding`、重试生成当前版本新任务、部分迁移零写入且当前偏好/版本保持、重试成功后历史归档与守卫、Reset 清场，以及 HTTP 信封、状态码与端到端流程。`api-smoke.mjs` 与 `ui-playwright.mjs` 分别验证 HTTP 契约和真实浏览器交互（含写回→重试新任务绑定的关键序列）。
