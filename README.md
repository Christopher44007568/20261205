# 20261205

本地化数字输入解析器（Go，仅标准库）。

把含地区分组符、小数符、百分号、正负号的输入解析为统一的精确内部数值，返回解析依据，
并通过版本化本地 HTTP API 提供结构化响应；任务支持取消归档与陈旧请求保护。

## 快速开始

```
go test -race ./...
LOCALNUMBER_ADDR=127.0.0.1:8080 go run ./cmd/server
```

```
curl -s -X POST -H 'Content-Type: application/json' \
  -d '{"input":"1.234.567,89","locale":"de-DE"}' \
  localhost:8080/api/v2/parse
```

详见 [docs/API.md](docs/API.md)。
