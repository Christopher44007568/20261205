# 分区联动滚动控制器

并排文档联动滚动的本地联调工程：Go 提供按请求隔离的数据服务，原生 HTML/CSS/JS
承担分区视图与滚动控制。左右文档的章节数量与内容高度均不同，控制器在章节、
段落、偏移比例三种同步策略之间切换，并支持随时暂停联动。

## 目录结构

```
linked-scroll/
├── cmd/server/main.go          # HTTP 服务入口（同时托管 web 静态资源）
├── internal/
│   ├── model/model.go          # 文档、锚点、映射表数据结构
│   ├── data/sample.go          # 四份高度/章节数不同的示例文档（含脚注、互引）
│   ├── mapping/
│   │   ├── anchor.go           # 折叠过滤与自上而下的高度布局
│   │   ├── strategies.go       # 章节 / 段落 / 偏移比例三种配对算法
│   │   └── resolve.go          # 偏移映射、跳转解析、最近共同节点回退
│   ├── service/
│   │   ├── manager.go          # 会话注册表，并发安全、请求隔离
│   │   ├── session.go          # 会话状态、纪元、暂停、折叠、跳转
│   │   ├── search.go           # 可取消搜索与迟到结果依赖边界
│   │   └── trace.go            # 轨迹事件、跳过原因、依赖边界类型
│   └── api/server.go           # REST 路由与统一响应信封
├── web/                        # 前端：index.html + css/app.css + js/*
└── tests/sync.test.mjs         # 前端纯函数的 Node 内置测试
```

## 运行

```bash
cd linked-scroll
go run ./cmd/server -addr :8080 -web web
# 浏览器打开 http://127.0.0.1:8080/
```

## 测试

```bash
go test -race ./...          # 后端单元 + HTTP 集成测试（含竞态检测）
node --test "tests/*.test.mjs"   # 前端同步纯函数测试
```

## 同步策略

- `chapter` 章节：章节标题按章节序号配对，章节内位置按可见高度插值；
  缺少对应章节时回退到最近章节并标记 `no-counterpart-chapter`。
- `paragraph` 段落：叶节点（段落/脚注）在匹配章节内按序号配对；
  无对应叶节点时回退到 `NearestCommonNode`（最近共同节点）。
- `offset` 偏移比例：仅按内容高度比例映射，目标锚点取距离最近的可见节点。

切换策略会丢弃旧映射表、纪元自增并重新建立全部配对，轨迹记录
`strategy.switched` 与 `mapping.rebuilt`。

## 关键行为

- **暂停联动**：`PUT /api/sessions/{id}/pause`。暂停期间滚动事件返回
  `sync.skipped` 且原因为 `link-paused`，另一侧保持原位置不移动。
- **跳转 / 搜索高亮 / 脚注跳转**：统一走 `jump`、`search`、`footnote`
  端点，优先使用当前映射；目标被折叠时回退到最近共同的可见节点，
  保证另一侧永远不会落到无对应内容或被隐藏的位置。
- **折叠段落**：折叠章节保留标题、隐藏后代；映射表随即重建。
  失效对应关系以 `nearest-common-fallback` 等原因写入轨迹。
- **切换对象 / 更改条件**：更换文档、策略、折叠状态或发起新搜索都会
  推进纪元（epoch）并取消在途任务。取消轨迹（`search.canceled`）与
  跳过原因可通过 `GET /api/sessions/{id}/traces` 随时查询。
- **迟到结果**：后台搜索完成时在单一入口比对纪元。过期结果不写入业务
  状态，只记录 `search.late` 并携带依赖边界（过期纪元 → 当前纪元、
  变更类型与时间），前端检查器以红色状态展示拦截原因。
- **并发隔离**：每个浏览器客户端持有独立 `Session`，内部状态互斥保护；
  每个 HTTP 响应都带唯一 `requestId`，`go test -race` 覆盖 8 个并发
  会话同时切换策略、暂停与搜索的场景。

## HTTP API 摘要

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/docs` | 文档目录 |
| POST | `/api/sessions` | 创建隔离会话 |
| GET | `/api/sessions/{id}` | 当前会话与映射表 |
| PUT | `/api/sessions/{id}/strategy` | 切换同步策略并重建映射 |
| PUT | `/api/sessions/{id}/object` | 切换一侧文档对象 |
| PUT | `/api/sessions/{id}/pause` | 暂停 / 恢复联动 |
| PUT | `/api/sessions/{id}/collapse` | 折叠 / 展开块 |
| POST | `/api/sessions/{id}/map-offset` | 滚动偏移映射（暂停时返回跳过） |
| POST | `/api/sessions/{id}/jump` | 显式跳转解析 |
| POST | `/api/sessions/{id}/footnote` | 脚注跳转解析 |
| POST | `/api/sessions/{id}/search` | 启动可取消的异步搜索 |
| GET | `/api/sessions/{id}/search?requestId=` | 查询搜索交付 / 迟到结果 |
| GET | `/api/sessions/{id}/traces` | 轨迹、取消记录与跳过原因 |
