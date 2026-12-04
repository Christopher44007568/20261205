# 混合方向文本编辑器（中英阿拉伯文混排）

浏览器内的双向（Bidi）文本编辑器，配合一个只提供测试语料的 Go HTTP 服务。
所有编辑、光标、选区和剪贴板处理都在页面完成；Go 服务不参与任何 Bidi 逻辑。

## 目录结构

- `web/js/bidi.js`：纯函数 Bidi 核心（字符类型、方向 run、L2 视觉重排、视觉光标、粘贴规范化），可在 Node 下单测。
- `web/js/editor.js`：编辑器模型与 DOM 渲染。模型文本永不包含 Bidi 控制符，显示方向只用 CSS isolate。
- `web/js/app.js`：页面启动、工具栏和模型检查面板。
- `server/`：Go HTTP 服务，`GET /api/paragraphs` 返回双向测试段落与 BCP-47 语言标记。
- `cmd/bidi-editor/main.go`：服务入口。
- `test/bidi.test.js`：Bidi 纯函数单元测试。
- `test/e2e/`：基于 Chrome DevTools Protocol 的端到端测试（零 npm 依赖）。

## 运行

```bash
go run ./cmd/bidi-editor -addr :8080 -static web
# 打开 http://127.0.0.1:8080/
```

## 测试

```bash
go test ./...                       # Go API 与语料隔离测试
node --test test/*.test.js          # Bidi 纯函数测试
bash scripts/test-e2e.sh            # 含浏览器端到端的完整套件
```

端到端测试通过 `CHROME_BIN` 指定 Chrome，可执行文件需支持远程调试端口。

## 关键设计

- **方向覆盖不改字符**：段落记录为 `{ text, dir }`，`dir=null` 表示按首强字符自动判断；
  LTR/RTL 覆盖只写入 `dir`，`text` 始终字节不变。
- **渲染层隔离**：每个方向 run 输出为 `<span dir="..." style="unicode-bidi:isolate">`，
  DOM 与模型都不插入 U+2066..U+2069、U+200E/F 等控制符。
- **粘贴规范化**：`normalizePastedText` 移除全部显式 Bidi 控制/隔离符，其余字符原样保留；
  反复粘贴解析，控制符计数恒为 0，不会无限增长。
- **视觉光标**：纯函数 `caretMap/moveCaret` 描述逻辑偏移与视觉位置映射；
  编辑器内方向键用渲染矩形选取最近的左/右视觉位置，跨方向边界不跳跃。
- **撤销恢复**：每次编辑后入栈完整快照（文本 + 段落方向 + 选区），撤销同时恢复原文与原方向。
- **复制可再解析**：复制写入干净的纯文本（逻辑顺序、零控制符）和自定义 JSON MIME，
  `parseClipboardPayload` 可再次解析且幂等。
- **过滤不破坏对象**：规范化函数不修改入参，编辑器语料加载与快照均做对象克隆。
