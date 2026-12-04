# 20261205

Repository initialized for 20261205.

## 高对比度主题设计器

实时调整前景色、背景色、边框与焦点轮廓，并在高对比度模式下
分别校验普通 / 焦点 / 禁用 / 选中四种状态（透明叠加按合成后的
最终颜色计算对比度）。

### 运行

```sh
go run ./cmd/hcdesigner -addr 127.0.0.1:8080 -delay 120ms
# 打开 http://127.0.0.1:8080
```

### 结构

- `cmd/hcdesigner/`：本地服务入口（静态文件 + `/api/`）
- `internal/server/`：Go 本地 API——可配置延迟响应，延迟后仍保留
  并回显原请求身份（`X-Request-Id` / `X-Owner-Id` / `X-Execution-Id`）；
  主题与草稿按归属隔离，草稿标明归属并支持继续处理
- `web/color.js`：颜色解析、透明叠加合成、WCAG 对比度
- `web/validate.js`：四种状态分别校验；组件-颜色依赖表支撑增量重查
- `web/state.js`：预览/提交分离（退出预览不写持久配置）、导入失败
  回滚、草稿保存
- `web/app.js`：双视图（编辑器 / 预览）同步，每轮同步建立独立执行身份

### 测试

```sh
go test ./...
node web/color.test.js && node web/validate.test.js \
  && node web/state.test.js && node web/api.test.js
```
