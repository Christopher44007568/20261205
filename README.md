# 20261205

Repository initialized for 20261205.

## 本地内容浏览 · 视图切换编排器

列表 / 详情 / 编辑三视图无闪烁切换 demo:

- `server/main.go` — Go 后端,按业务键返回模拟记录(`GET /api/records/{key}`),
  并跟踪切换记录(`POST /api/transitions`、`POST /api/transitions/{id}/commit|cancel`、
  `POST /api/cleanup`),所有响应带明确 `status` 字段。
- `web/app.js` — 视图切换编排器:单调递增 token 保证快速连点时只有最后一次提交生效;
  旧切换的动画结束回调先校验 token,不会重新隐藏内容;原生 `document.startViewTransition`
  不可用时直接进入静态终态;返回列表时恢复来源卡片的滚动位置与焦点;
  `pagehide` 时通过 `sendBeacon` 清理服务端未完成切换记录。
- `test/verify.mjs` — 通过 CDP 驱动 Chrome 的端到端验证(原生路径 + 降级路径各 12 次切换)。

### 运行

```sh
go run ./server          # http://127.0.0.1:8787
```

### 验证

```sh
node test/verify.mjs     # 需要可用的 Chrome(见 test/cdp.mjs 中 CHROME 路径)
```
