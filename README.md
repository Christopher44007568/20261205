# 本地化日期区间选择器 / Localized Date Range Picker

前后端一体的本地化日期区间选择：本地日历日期 + IANA 时区换算出绝对 UTC
筛选边界，支持跨月区间、键盘选择、多语言文案，以及可与后端对账的结构化
失败响应。

## 运行

```bash
go test ./...            # 后端单元与 HTTP 测试
go run .                 # 默认监听 :8080，可用 PORT=:19091 覆盖
cd web && npm test       # 前端纯逻辑与组件测试（Node 内置 test runner）
```

打开 `http://localhost:<port>/` 即可使用。静态资源通过 `go:embed` 打进
单个二进制，时区数据库通过 `time/tzdata` 内嵌，容器内无需安装 tzdata。

## 需求与实现对照

- 开始/结束日期与跨月区间：`web/js/calendar.js` 双月面板，区间可横跨两个
  月份并高亮；点击逻辑自动归一为 start ≤ end（`pickDate`）。
- 时区切换只重算边界：`web/js/state.js` 的 `setTimezone` 不清空
  `startISO/endISO`，仅由 `boundaries()` 重新推导；Go 侧对应
  `internal/daterange.Compute`，两侧边界结果一致（测试互校）。
- 本地日期 + 绝对时间边界：本地日期始终按 `yyyy-MM-dd` 保留并以
  `Intl.DateTimeFormat` 按目标语言展示；边界是 `[当日0点, 结束次日0点)`
  的 UTC 半开区间，DST 用两次偏移校正保证稳定。
- 终点早于起点阻止提交：前端 `validationResult()` 禁用提交按钮且保留
  无效输入；后端 `Validate` 返回 `END_BEFORE_START` 字段级错误，HTTP 400。
- 键盘选择：方向键按天移动（上下按周），PageUp/PageDown 换月，Enter
  选中；焦点移出可见月份时双月面板整体滑动，焦点始终位于当前月。
- 目标语言文案：`web/js/i18n.js` 提供 en-US / zh-CN / ja-JP 三套文案，
  日期本身用 `Intl` 按 locale 渲染（含每周首日）。
- 后端失败响应对账：所有错误统一信封
  `{error, code, fields:[{field,code,reason}]}`，错误码与前端本地校验共用
  （`MISSING_FIELD` / `INVALID_DATE` / `INVALID_TIMEZONE` /
  `END_BEFORE_START` 等）。
- 两个视图同步：日历视图与表单视图订阅同一个 store（`state.js`），任一侧
  修改即时推送另一侧。
- 历史中继续当前操作：历史抽屉是独立面板，打开不触碰当前选择；点击历史
  记录通过同一 store 路径回填，抽屉保持打开。
- 旧数据导入核对归属：`POST /api/daterange/import` 只在载荷 `ownerId`
  与请求用户一致时恢复为草稿，否则返回 403 `OWNER_MISMATCH`；草稿读取
  同样按归属隔离。页面上的 “foreign owner” 复选框可演示拒绝路径。

## HTTP 接口

所有接口用 `X-User-Id` 头标识归属（也支持 `?owner=`）。

- `POST /api/daterange/query` 校验并换算，成功后写入历史
- `POST /api/daterange/validate` 只校验/换算，不落库
- `GET  /api/daterange/history` 仅返回当前用户的历史
- `POST /api/daterange/drafts` / `GET /api/daterange/drafts/{id}` 草稿
- `POST /api/daterange/import` 旧操作重放（含归属核对）
- `GET  /api/daterange/meta` 支持的 locale 列表

## 目录

```
main.go                     HTTP 服务 + go:embed 静态资源
internal/daterange/         纯 Go 边界换算、校验、locale
internal/store/             历史/草稿内存存储与归属检查
internal/api/               HTTP 路由与结构化失败信封
web/js/dateutil.js          纯日期/时区工具（可被 Node 直接测试）
web/js/state.js             共享 store、键盘状态、派生边界
web/js/{calendar,form,history}.js  三个订阅同一 store 的视图
web/tests/                  node:test 前端测试
```
