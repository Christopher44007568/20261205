import { launchChrome, CDP, openPage, evaluate, waitFor } from "./cdp.mjs";

const BASE = "http://127.0.0.1:8787";
let passed = 0;
let failed = 0;

function assert(cond, name) {
  if (cond) {
    passed++;
    console.log("  PASS " + name);
  } else {
    failed++;
    console.log("  FAIL " + name);
  }
}

async function serverTransitions() {
  const res = await fetch(BASE + "/api/transitions");
  return (await res.json()).transitions;
}

const viewExpr = `(Object.entries({list:'#view-list',detail:'#view-detail',edit:'#view-edit'})
  .find(([k,s]) => !document.querySelector(s).hidden) || [null])[0]`;

async function currentView(cdp, sid) {
  return evaluate(cdp, sid, viewExpr);
}

async function main() {
  const { proc, wsUrl } = await launchChrome();
  const cdp = await CDP.connect(wsUrl);
  try {
    await runNativeTests(cdp);
    await runFallbackTests(cdp);
    await runCleanupTest(cdp);
  } finally {
    cdp.close();
    proc.kill();
  }
  console.log(`\n结果: ${passed} 通过, ${failed} 失败`);
  process.exit(failed ? 1 : 0);
}

async function newPage(cdp, { disableViewTransition = false } = {}) {
  const sid = await openPage(cdp);
  await cdp.send("Emulation.setDeviceMetricsOverride", {
    width: 700, height: 360, deviceScaleFactor: 1, mobile: false,
  }, sid);
  if (disableViewTransition) {
    await cdp.send("Page.addScriptToEvaluateOnNewDocument", {
      source: "delete Document.prototype.startViewTransition; delete document.startViewTransition;",
    }, sid);
  }
  await cdp.send("Page.navigate", { url: BASE + "/" }, sid);
  await waitFor(cdp, sid, `document.querySelectorAll('.card').length === 6`);
  return sid;
}

async function runNativeTests(cdp) {
  console.log("\n[原生 View Transition 路径]");
  const sid = await newPage(cdp);
  assert(await evaluate(cdp, sid, `document.getElementById('transition-mode').textContent.includes('原生')`),
    "模式标识为原生 View Transition");

  // 让列表可滚动,记录来源卡片位置关系。
  await evaluate(cdp, sid, `window.scrollTo(0, 120)`);
  const scrollBefore = await evaluate(cdp, sid, `window.scrollY`);
  assert(scrollBefore > 0, "列表已滚动(scrollY=" + scrollBefore + ")");

  // 连续 12 次切换:card -> detail -> edit -> detail -> list,循环多轮。
  const keys = ["gamma", "alpha", "zeta"];
  let switches = 0;
  for (const key of keys) {
    await evaluate(cdp, sid, `document.querySelector('.card[data-key="${key}"]').click()`);
    await waitFor(cdp, sid, `!document.querySelector('#view-detail').hidden`);
    switches++;
    await evaluate(cdp, sid, `document.getElementById('btn-edit').click()`);
    await waitFor(cdp, sid, `!document.querySelector('#view-edit').hidden`);
    switches++;
    await evaluate(cdp, sid, `document.getElementById('btn-back-edit').click()`);
    await waitFor(cdp, sid, `!document.querySelector('#view-detail').hidden`);
    switches++;
    await evaluate(cdp, sid, `document.getElementById('btn-back').click()`);
    await waitFor(cdp, sid, `!document.querySelector('#view-list').hidden`);
    switches++;
  }
  assert(switches >= 10, `实际完成 ${switches} 次视图切换(>=10)`);

  // 原生过渡的收尾(滚动/焦点恢复)发生在动画 finished 之后,等待提交完成。
  await waitFor(cdp, sid, `document.getElementById('status-line').textContent.includes('已切换到 list')`);

  const viewAfter = await currentView(cdp, sid);
  assert(viewAfter === "list", "多轮切换后回到列表视图");

  const scrollAfter = await evaluate(cdp, sid, `window.scrollY`);
  assert(Math.abs(scrollAfter - scrollBefore) < 2,
    `滚动位置恢复(${scrollBefore} -> ${scrollAfter})`);

  const focused = await evaluate(cdp, sid,
    `document.activeElement && document.activeElement.dataset ? document.activeElement.dataset.key : null`);
  assert(focused === "zeta", `焦点恢复到最后来源卡片(实际:${focused})`);

  // 返回路径:detail -> edit -> back -> back -> list。
  await evaluate(cdp, sid, `document.querySelector('.card[data-key="beta"]').click()`);
  await waitFor(cdp, sid, `!document.querySelector('#view-detail').hidden`);
  await evaluate(cdp, sid, `document.getElementById('btn-edit').click()`);
  await waitFor(cdp, sid, `!document.querySelector('#view-edit').hidden`);
  await evaluate(cdp, sid, `history.back()`);
  await waitFor(cdp, sid, `!document.querySelector('#view-detail').hidden`);
  await evaluate(cdp, sid, `history.back()`);
  await waitFor(cdp, sid, `!document.querySelector('#view-list').hidden`);
  assert((await currentView(cdp, sid)) === "list", "history.back 返回路径完整");

  // 连续快速点击:同一宏任务内点击三张卡,只有最后一次允许提交。
  const before = await serverTransitions();
  await evaluate(cdp, sid, `
    document.querySelector('.card[data-key="alpha"]').click();
    document.querySelector('.card[data-key="beta"]').click();
    document.querySelector('.card[data-key="delta"]').click();
  `);
  await waitFor(cdp, sid, `!document.querySelector('#view-detail').hidden
    && document.getElementById('detail-title').textContent.length > 0`);
  await new Promise((r) => setTimeout(r, 800));
  const title = await evaluate(cdp, sid, `document.getElementById('detail-title').textContent`);
  const rec = await (await fetch(BASE + "/api/records/delta")).json();
  assert(title === rec.title, "快速连点后仅最后一次提交生效(显示 delta)");
  assert(await evaluate(cdp, sid, `!document.querySelector('#view-detail').hidden`),
    "旧切换的动画结束事件未重新隐藏内容");
  const after = await serverTransitions();
  const newOnes = after.filter((t) => !before.some((b) => b.id === t.id));
  const committed = newOnes.filter((t) => t.state === "committed");
  const pending = newOnes.filter((t) => t.state === "pending");
  assert(committed.length === 1, `服务端仅 1 条已提交记录(实际 committed=${committed.length})`);
  assert(pending.length === 0, `服务端无残留 pending 记录(实际 pending=${pending.length})`);
}

async function runFallbackTests(cdp) {
  console.log("\n[静态降级路径(无 View Transition API)]");
  const sid = await newPage(cdp, { disableViewTransition: true });
  assert(await evaluate(cdp, sid, `document.getElementById('transition-mode').textContent.includes('降级')`),
    "模式标识为静态降级");
  assert(await evaluate(cdp, sid, `typeof document.startViewTransition === 'undefined'`),
    "页面内 startViewTransition 已被移除");

  await evaluate(cdp, sid, `window.scrollTo(0, 100)`);
  const scrollBefore = await evaluate(cdp, sid, `window.scrollY`);

  // 降级路径同样连续切换 10 次以上。
  let switches = 0;
  for (const key of ["alpha", "epsilon", "beta"]) {
    await evaluate(cdp, sid, `document.querySelector('.card[data-key="${key}"]').click()`);
    await waitFor(cdp, sid, `!document.querySelector('#view-detail').hidden`);
    switches++;
    await evaluate(cdp, sid, `document.getElementById('btn-edit').click()`);
    await waitFor(cdp, sid, `!document.querySelector('#view-edit').hidden`);
    switches++;
    await evaluate(cdp, sid, `history.back()`);
    await waitFor(cdp, sid, `!document.querySelector('#view-detail').hidden`);
    switches++;
    await evaluate(cdp, sid, `history.back()`);
    await waitFor(cdp, sid, `!document.querySelector('#view-list').hidden`);
    switches++;
  }
  assert(switches >= 10, `降级路径完成 ${switches} 次切换(>=10)`);

  const scrollAfter = await evaluate(cdp, sid, `window.scrollY`);
  assert(Math.abs(scrollAfter - scrollBefore) < 2,
    `降级路径滚动位置恢复(${scrollBefore} -> ${scrollAfter})`);
  const focused = await evaluate(cdp, sid,
    `document.activeElement && document.activeElement.dataset ? document.activeElement.dataset.key : null`);
  assert(focused === "beta", `降级路径焦点恢复(实际:${focused})`);

  // 降级下快速连点:直接同步进入静态终态,只有最后一次生效。
  await evaluate(cdp, sid, `
    document.querySelector('.card[data-key="alpha"]').click();
    document.querySelector('.card[data-key="gamma"]').click();
  `);
  await waitFor(cdp, sid, `!document.querySelector('#view-detail').hidden`);
  await new Promise((r) => setTimeout(r, 500));
  const rec = await (await fetch(BASE + "/api/records/gamma")).json();
  const title = await evaluate(cdp, sid, `document.getElementById('detail-title').textContent`);
  assert(title === rec.title, "降级路径快速连点仅最后一次生效(显示 gamma)");
  assert(await evaluate(cdp, sid, `!document.querySelector('#view-detail').hidden`),
    "降级路径内容未被旧事件隐藏");
}

async function runCleanupTest(cdp) {
  console.log("\n[页面关闭清理]");
  const sid = await newPage(cdp);
  // 制造一条永不提交的 pending 记录(模拟未完成的切换)。
  await evaluate(cdp, sid, `
    (async () => {
      const res = await fetch('/api/transitions', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ view: 'detail', recordKey: 'alpha' }),
      });
      const data = await res.json();
      orchestrator.pendingServerIds.add(data.id);
      window.__pendingId = data.id;
    })()
  `);
  await waitFor(cdp, sid, `!!window.__pendingId`);
  const pendingId = await evaluate(cdp, sid, `window.__pendingId`);
  const beforeCleanup = await serverTransitions();
  assert(beforeCleanup.some((t) => t.id === pendingId && t.state === "pending"),
    "关闭前存在 pending 切换记录");

  // 关闭页面(导航离开触发 pagehide -> sendBeacon 清理)。
  await cdp.send("Page.navigate", { url: "about:blank" }, sid);
  await new Promise((r) => setTimeout(r, 800));
  const afterCleanup = await serverTransitions();
  assert(!afterCleanup.some((t) => t.id === pendingId),
    "页面关闭后未完成切换记录已清理");
}

main().catch((e) => { console.error(e); process.exit(1); });
