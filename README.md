# 阅读进度与返回点管理器（Go 可复现样例）

为多章节阅读页面提供的数据服务：用户从脚注、术语或搜索结果打开详情后，
可以回到原段落、原选区和原滚动位置；章节内容变化后自动重新映射返回点，
无法定位时落到最近章节标题并说明原因。

## 目录结构

- `rrm/`：核心领域库（无第三方依赖，仅用标准库）
  - `types.go` 领域类型；`anchor.go` 锚点定位与重映射；`content.go` 章节更新/删除
  - `points.go` 返回点生命周期；`progress.go` 阅读进度；`restore.go` 恢复提示语义
  - `store.go` JSON 文件存储（原子写）与内存存储
- `server/`：HTTP 数据服务（标准库 `net/http`，路由见 `docs/API.md`）
- `cmd/demo/`：固定时钟、固定脚本的可复现演示，输出 `demo/output.json`
- `cmd/server/`：HTTP 服务入口
- `demo/output.json`：已生成的确定性样例，页面可直接逐字段比较

## 快速开始

```bash
go test ./...                                  # 单元测试 + HTTP 端到端测试
go run ./cmd/demo --out demo/output.json       # 重新生成确定性样例
go run ./cmd/server --addr :8080               # 启动数据服务
```

演示程序使用每 30 秒推进一次的固定时钟和内存存储，重复运行输出逐字节一致，
适合作为页面对照基线。

## 需求与实现对照

- 三类返回点：脚注固定段落锚点、术语固定选区锚点（含引文与 rune 区间）、
  搜索支持段落/选区，三者都保存 `scrollFraction` 滚动位置，见 `rrm/points.go`。
- 内容变化重映射：原块保留则精确定位；选区原文移动则在全章按空白归一化引文重定位；
  见 `rrm/anchor.go` 的 `remapAnchor`，每次处理写入 `history` 重映射记录。
- 无法定位回退：落到不晚于原位置的最近标题块（`nearestHeading`）；
  章节整体删除时按章节 `order` 选择最近存活章节并落在其首个标题，
  `status=fallback` 且 `reason` 记录可读原因，见 `rrm/content.go`。
- 失效清除：无章节可回退时标记 `invalid`，用户调用 `ClearInvalidPoints` 清除。
- 刷新不重复恢复：恢复提示过滤 `dismissed/consumed` 项与已删除进度；
  放弃动作持久化，重新装载存储后仍然生效，见 `rrm/restore.go`。
- 可见后保留差异与未处理位置：`MarkVisible` 冻结快照，同章节不同来源
  （脚注/术语/搜索/阅读进度）的落点差异写入 `diffs`，未处理项保留在
  `unresolvedIds`，关闭提示也不删除。

## 重映射规则细节

1. 段落锚点：目标块仍存在即保持 `active`，块被删且无引文时回退最近标题。
2. 选区锚点：先在原块按引文匹配，再全章搜索引文；命中为 `remapped`，
   未命中回退最近标题为 `fallback`。
3. 章节删除：最近章节距离相同优先后一章，标题锚点滚动位置归零。
4. 阅读进度与返回点使用同一套锚点重映射逻辑，版本号同步更新。
