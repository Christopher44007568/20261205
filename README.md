# 多语言下载文件名生成器

Go 本地服务 + 静态页面，根据当前语言、文档类型和版本生成跨系统合法的下载文件名，
并演示非法字符清理、RTL/方向控制符清理、同日多次下载稳定序号、重名冲突候选、
不可变下载记录、草稿同步统计与纯展示筛选。

## 运行

```bash
go run . -addr :8080 -web web
# 浏览器打开 http://localhost:8080
```

环境的 `/tmp` 若为满载 tmpfs，可指定 Go 临时目录：

```bash
GOTMPDIR=$PWD/.tmp GOCACHE=$PWD/.gocache go run . -addr :8080
```

测试：

```bash
go test ./...
```

## 文件名规则

生成结构：`{标题}_{文档类型}_{语言}_{版本}_{日期}[_序号]{扩展名}`，
每个用户可控组件先独立清理再以 `_` 拼接，分隔符无法通过标题或版本注入。

- **方向控制符**：移除 LRM/RLM、LRE/RLE/PDF/LRO/RLO、LRI/RLI/FSI/PDI、
  ZWSP/ZWNJ/ZWJ、软连字符与 BOM（`internal/filename/sanitize.go`）。
- **非法字符**：按目标系统替换为 `_`，连续下划线合并，边缘分隔符裁剪。
- **系统规则**：`portable`（默认，所有系统交集）、`windows`、`macos`、`linux`；
  Windows 保留设备名（CON、PRN、COM1…）自动加 `file_` 前缀，结尾点/空格被裁剪。
- **长度限制**：Windows/macOS 255 个码点，Linux 255 字节（按 rune 边界截断），
  截断时为扩展名保留空间。
- **稳定序号**：按 `文档 + 版本 + 日期` 计数，首次下载无后缀，之后为 `_02`、`_03`；
  换日期或换版本从 1 重新开始。
- **重名冲突**：已占用的名称返回 HTTP 409 与 `_alt1`、`_alt2`、`_alt3` 替代候选，
  绝不静默覆盖（`internal/service/store.go` 的 `AppendRecord`）。

## 关键不变量

- **记录不可变**：只有新增下载的接口，没有更新/删除接口；切换语言或文档类型只影响
  下一次预览名称，历史记录保持原样。
- **草稿不计同步**：`pending_draft` 文档 `CanSync()` 恒为 false，`/api/sync-stats`
  双重校验 `synced && canSync`，`draftsIncludedInSynced` 恒为 0。
- **筛选只改展示**：`/api/documents?status=&synced=` 只收窄返回范围，不写任何状态。
- **场景隔离**：切换场景只更换演示上下文，各场景的记录与序号计数器互不影响。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/scenarios` | 列出可切换场景与当前场景 |
| POST | `/api/scenarios/active` | 切换当前场景 |
| GET | `/api/documents` | 文档列表，支持 `status`、`synced` 展示筛选 |
| GET | `/api/reference-data` | 语言与文档类型目录 |
| POST | `/api/filenames/preview` | 预览计划文件名（不落库），含清理告警与冲突预判 |
| POST | `/api/downloads` | 确认下载，写入不可变记录；冲突返回 409 + 候选 |
| GET | `/api/records` | 当前场景的下载记录（新到旧） |
| GET | `/api/sync-stats` | 同步统计，草稿永不计入已同步 |

## 目录结构

```
main.go                      HTTP 入口与静态资源挂载
internal/filename/           纯文件名生成逻辑（sanitize/builder）+ 单元测试
internal/service/            场景样例数据、不可变记录存储、HTTP 处理器 + 测试
web/                         页面可消费的静态前端（index.html / app.js / styles.css）
```
