# 20261205

Repository initialized for 20261205.

## 本地格式实验台

输入日期、数字和金额，比较多个 locale 与时区下的格式表现，并生成可复制的格式配置说明。

### 启动

```bash
# 1. 用 Go 接口桩为“本地格式实验流程”生成边界数据（可本地重试）
cd stub && go run . -out ../web/boundary-data.json -retry 3

# 2. 启动静态服务
cd ../web && python3 -m http.server 8080
# 打开 http://localhost:8080
```

### 功能要点

- **跨时区日期**：切换时区后跨日日期正确变化，并标注与参考时区的日历日差异。
- **locale 回退**：不支持或语法非法的 locale 明确回退到运行时默认值并标明来源，不抛错退出。
- **分项处理**：日期跨时区、货币小数位（JPY=0 / BHD=3 等）、负数格式分别独立展示。
- **复制说明**：`复制格式说明` 为纯函数，不修改当前预览。
- **历史对比**：切换配置后历史快照保留；导入历史时按对象身份（id 或结构哈希）去重。
- **错误定位**：非法输入返回带字段标识的错误（如 `dateInput`、`currencyInput`）。

### 目录

- `web/` 实验台前端（原生 HTML/JS，依赖浏览器 Intl API）
- `stub/` Go 边界数据接口桩（`BoundaryProvider` 接口 + 本地静态实现 + 重试与原子写入）

### 测试

```bash
cd stub && go test ./...
```
