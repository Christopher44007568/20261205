# 阅读进度与返回点管理器 — HTTP 接口

服务入口：`go run ./cmd/server --addr :8080 --state testdata/rrm-state.json`

所有请求/响应均为 JSON。章节内容更新（`PUT` 已存在章节）会自动触发该章节上
全部返回点与阅读进度的重新映射，响应体的 `remapped` 字段给出每个点的新状态。

## 资源接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/health` | 健康检查 |
| GET | `/state` | 导出完整管理器状态，供页面比较 |
| PUT | `/books/{bookID}` | 创建/更新书籍 |
| GET | `/books/{bookID}` | 读取书籍与章节 |
| PUT | `/books/{bookID}/chapters/{chapterID}` | 新建章节；章节已存在时按新版本重映射 |
| DELETE | `/books/{bookID}/chapters/{chapterID}` | 删除章节，返回点回退最近章节标题 |
| POST | `/books/{bookID}/points` | 创建返回点（footnote/term/search） |
| GET | `/books/{bookID}/points?status=fallback` | 列出返回点，可按状态过滤 |
| GET | `/points/{id}` | 读取单个返回点（含重映射历史） |
| POST | `/points/{id}/consume` | 消费返回点（用户已返回） |
| POST | `/points/{id}/dismiss` | 放弃返回点，刷新后不再恢复 |
| POST | `/points/clear-invalid` | 清除全部失效返回点 |
| PUT | `/books/{bookID}/progress/{chapterID}` | 保存章节阅读进度 |
| GET | `/books/{bookID}/progress` | 列出全部阅读进度 |
| DELETE | `/books/{bookID}/progress/{chapterID}` | 放弃阅读进度 |

## 恢复提示接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/books/{bookID}/restore/bundle` | 构造恢复提示；已放弃/已消费项不会出现 |
| GET | `/restore/{snapshotID}` | 读取冻结快照 |
| POST | `/restore/{snapshotID}/visible` | 提示对用户可见瞬间冻结 |
| POST | `/restore/{snapshotID}/items/{itemID}/restore` | 恢复单项 |
| POST | `/restore/{snapshotID}/items/{itemID}/dismiss` | 放弃单项（持久化，刷新不恢复） |
| POST | `/restore/{snapshotID}/close` | 关闭提示，未处理位置保留 |

## 返回点请求体示例

```json
{
  "source": "term",
  "ref": "重映射",
  "chapterId": "ch1",
  "anchor": {
    "kind": "selection",
    "blockId": "p2",
    "quote": "重映射",
    "startRune": 3,
    "endRune": 6,
    "scrollFraction": 0.34
  }
}
```

来源与锚点约束：

- `footnote` 必须使用 `paragraph` 锚点，记录段落与滚动位置。
- `term` 必须使用 `selection` 锚点，记录选区原文、rune 区间与滚动位置。
- `search` 可使用 `paragraph` 或 `selection` 锚点，记录命中位置与滚动位置。

## 状态语义

- `active`：锚点可精确定位。
- `remapped`：章节内容变化后按段落保留或选区引文重新定位。
- `fallback`：目标删除或无法定位，已落到最近章节标题，`reason` 说明原因。
- `dismissed`：用户在恢复提示中放弃，刷新/重启后不再恢复。
- `consumed`：返回操作已消费。
- `invalid`：无章节可回退，等待用户通过 `clear-invalid` 清除。
