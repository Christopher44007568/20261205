# 20261205

# ICU 复数边界测试矩阵

按语言生成 ICU/CLDR 复数边界测试候选样例（零、负、小数、极大值、范围内），
求值每条规则并显示实际命中的分支；对「缺失复数类别」和「同一数值命中多条
规则」分别诊断，规则重复时标注 CLDR 首匹配优先级。纯 Go 标准库实现，前端
静态资源通过 `embed` 打包进单个二进制。

## 运行

```bash
go run .                 # 默认监听 :8080
ADDR=127.0.0.1:28099 go run .
go test ./...            # 单元测试
```

无外网依赖：CLDR 规则解析、操作数计算均为自有实现，极大值用 `math/big`
精确处理，不经过二进制浮点。

## 关键设计

- **五组候选** `internal/plural/candidates.go`：`zero / negative / decimal /
  large / in_range`。`in_range` 由该语言规则中实际出现的常量与 0..25 扫描
  派生，语言切换后整体重新生成。
- **零值不合并**：`0`、`-0`、`0.0`、`0.00`、`-0.0` 是不同候选，因为真实
  零值与数字格式差异（v/w、f/t 不同）必须分别测试。
- **精确操作数** `internal/plural/operand.go`：定点小数字符串直接解析为
  `big.Int`/`big.Rat`，计算 n/i/f/t/v/w，负数仅由 `negative` 标记，参与
  运算的操作数按 CLDR 规定取绝对值。
- **规则引擎** `rule.go`/`evaluate.go`：支持 `and/or`、`mod`、`is/is not`、
  `within/not within`、区间 `a..b` 与逗号列表；每条 relation 留下
  `RelationTrace`（来源、实际值、是否通过），导出矩阵可追溯每条命中依据。
- **两类诊断分离** `matrix.go`：`missing_category`（缺少类别，缺 `other`
  为 error，其余为 warning）与 `duplicate_rule`（同一输入命中多规则，列出
  全部命中及优先级 P1、P2…，并说明首匹配胜出）。
- **版本化** `internal/server`：每次刷新生成递增 `version`，保留最近 20
  个版本，可按 `?version=n` 回看；所有响应携带 `schemaVersion`。
- **空结果样例** `GET /api/v1/empty`：返回带版本号的零行矩阵样例，供样例
  接口对接使用。
- **幂等处理** `POST .../resolve`：携带 `idempotencyKey`，重复重试返回
  `duplicate:true` 且不重复生效；后台刷新会把已处理记录带入新版本。

## HTTP 接口（前缀 /api/v1）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/meta` | schema 版本、六类类别、候选分组、诊断类型 |
| GET | `/empty?language=xx` | 版本化空结果样例 |
| GET | `/languages` | 内置语言与已定义类别 |
| GET | `/matrix/{lang}` | 最新矩阵，`?version=n` 取指定版本 |
| GET | `/matrix/{lang}/versions` | 该语言保留的版本号 |
| GET | `/matrix/{lang}/export?format=json|csv` | 导出，含命中类别/优先级/规则/诊断 ID |
| POST | `/matrix` | 提交自定义规则生成矩阵（用于制造规则重复） |
| POST | `/refresh/{lang}` | 后台刷新，产生新版本并保留处理记录 |
| POST | `/diagnostics/{lang}/resolve` | 幂等标记一条诊断已处理 |

## 前端（web/）

- 两个视图：**边界矩阵** 与 **诊断清单**；诊断视图内含「缺失类别」「规则
  重复」两份独立清单，各自维护选择/备注草稿，可分别处理。
- 切换语言即重新生成候选样例与版本下拉。
- 后台刷新只重渲染数据，不重建输入控件：草稿、已处理状态和当前焦点
  （含光标位置）在刷新后恢复；并发刷新用 token 丢弃过期响应。
- 点击矩阵行打开命中依据弹窗，逐条展示 relation 的实际值与通过情况。

内置语言：en、fr、ja、ru、pl、ar、cy（六类齐全）、he、is、hi。
