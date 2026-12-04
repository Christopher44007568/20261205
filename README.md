# i18nconv — 翻译资源格式转换器

在 JSON、PO、CSV 之间批量转换翻译资源，保留注释、上下文键（msgctxt）和
复数信息，并对目标格式无法表达的内容生成显式损失报告。

## 构建

```sh
go build -o i18nconv ./cmd/i18nconv
```

## CLI

```sh
i18nconv matrix                                        # 字段能力矩阵
i18nconv convert --from po --to json [--yes] FILE...   # 批量转换
i18nconv roundtrip --from po --to csv FILE...          # 往返一致性校验
i18nconv serve --addr :8080 --export-dir exports       # HTTP 服务
```

- **能力矩阵先行**：转换前按矩阵判定目标格式能表达哪些字段；不支持的
  内容逐条进入损失报告，绝不静默丢弃。
- **确认后导出**：`convert` 先输出计划与损失报告，确认（`--yes` 或交互
  输入 `y`）后才写文件；取消不落盘任何半成品。
- **不覆盖已有文件**：输出路径已存在时转换失败并提示。
- **检查点核对**：每次导出记录检查点（`.i18nconv/checkpoints/`）。重复
  同类动作时，若旧检查点版本与当前转换器版本冲突，先核对并以
  `--acknowledge-checkpoint` 显式确认后继续。
- **往返定位丢失字段**：`roundtrip` 将资源转换到目标格式再转回，逐项
  比对可表达字段；丢失/变化的字段按条目和字段名列出。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/matrix` | 字段能力矩阵 |
| POST | `/api/convert` | 计划转换，返回任务与损失报告 |
| POST | `/api/export` | `{job_id, confirm}` 确认导出或取消 |
| POST | `/api/roundtrip` | 往返一致性报告 |

`/api/convert` 接受 `idempotency_key` 与 `delay_ms`：接口延迟后客户端
重试时，相同幂等键返回同一任务（`replayed: true`），不会产生重复转换，
便于定位差异。

## 格式说明

- **JSON**：扁平 i18next 风格键（`key`、`key_ctx`、`key_plural`、
  `key_plural_N`），保留的 `@meta` 对象记录复数源串与上下文切分，保证
  含下划线的键往返一致。不支持注释/引用/标志。
- **PO**：完整 gettext PO，支持 msgctxt、msgid_plural、msgstr[N] 及
  `#`、`#.`、`#:`、`#,` 全部注释类型。
- **CSV**：`key,context,plural_id,singular,plural_1..N,comment` 列；
  支持译者注释，不支持提取注释/引用/标志。

## 测试

```sh
go test ./...
```
