"use strict";

// ========== 滚动锁定协调器 ==========
// 多层各自申请/释放锁；引用计数归零才恢复背景滚动；
// 滚动条宽度补偿只在 0 -> 1 时执行一次，避免布局跳动。
const scrollLockCoordinator = (() => {
  const holders = new Set();
  let compensated = false;
  let savedOverflow = "";
  let savedPaddingRight = "";

  function scrollbarWidth() {
    return window.innerWidth - document.documentElement.clientWidth;
  }

  function applyLock() {
    savedOverflow = document.body.style.overflow;
    savedPaddingRight = document.body.style.paddingRight;
    const width = scrollbarWidth();
    document.body.style.overflow = "hidden";
    if (width > 0) {
      const base = parseFloat(getComputedStyle(document.body).paddingRight) || 0;
      document.body.style.paddingRight = `${base + width}px`;
    }
    compensated = true;
  }

  function releaseLock() {
    document.body.style.overflow = savedOverflow;
    document.body.style.paddingRight = savedPaddingRight;
    compensated = false;
  }

  return {
    acquire(id) {
      if (holders.has(id)) return;
      holders.add(id);
      if (holders.size === 1 && !compensated) applyLock();
      renderLockStatus();
    },
    release(id) {
      if (!holders.delete(id)) return;
      if (holders.size === 0) releaseLock();
      renderLockStatus();
    },
    releaseAll() {
      if (holders.size === 0) return;
      holders.clear();
      releaseLock();
      renderLockStatus();
    },
    count() {
      return holders.size;
    },
  };
})();

// ========== 层栈：Esc 只关闭最上层 ==========
const layerStack = [];

function pushLayer(id, el) {
  el.classList.remove("hidden");
  scrollLockCoordinator.acquire(id);
  layerStack.push({ id, el });
}

function closeLayer(id) {
  const idx = layerStack.findIndex((l) => l.id === id);
  if (idx === -1) return;
  layerStack[idx].el.classList.add("hidden");
  layerStack.splice(idx, 1);
  scrollLockCoordinator.release(id);
}

function closeTopLayer() {
  const top = layerStack[layerStack.length - 1];
  if (top) closeLayer(top.id);
}

document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") closeTopLayer();
});

// ========== 状态展示 ==========
const lockCountEl = document.getElementById("lock-count");
const bodyPaddingEl = document.getElementById("body-padding");
const scrollPosEl = document.getElementById("scroll-pos");

function renderLockStatus() {
  lockCountEl.textContent = String(scrollLockCoordinator.count());
  bodyPaddingEl.textContent =
    document.body.style.paddingRight || "(未补偿)";
}

window.addEventListener("scroll", () => {
  scrollPosEl.textContent = String(Math.round(window.scrollY));
});

// ========== 协调轮次 ==========
// 收到后台新版本：先释放上一轮资源，再开始新一轮。
// 筛选变化后：待确认内容不能进入完成列表。
const versionEl = document.getElementById("version");
const pendingListEl = document.getElementById("pending-list");
const doneListEl = document.getElementById("done-list");
const filterEl = document.getElementById("filter");

let currentVersion = null;
let roundCleanups = [];

function releaseRoundResources() {
  for (const cleanup of roundCleanups) cleanup();
  roundCleanups = [];
  // 上一轮可能遗留的层与锁全部释放，恢复页面交互。
  while (layerStack.length > 0) closeTopLayer();
  scrollLockCoordinator.releaseAll();
}

function renderItems(items) {
  pendingListEl.textContent = "";
  doneListEl.textContent = "";
  for (const item of items) {
    const li = document.createElement("li");
    const span = document.createElement("span");
    span.textContent = item.title;
    li.appendChild(span);
    if (item.status === "done") {
      // 只有服务端确认完成的条目才允许进入完成列表。
      doneListEl.appendChild(li);
    } else {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.textContent = "确认";
      btn.addEventListener("click", () => confirmItem(item.id));
      li.appendChild(btn);
      pendingListEl.appendChild(li);
    }
  }
}

async function fetchSample() {
  const res = await fetch(`/api/coordinator/sample?filter=${filterEl.value}`);
  return res.json();
}

async function syncRound() {
  const data = await fetchSample();
  if (data.version !== currentVersion) {
    // 新版本：先释放上一轮资源，再开启新一轮协调。
    releaseRoundResources();
    currentVersion = data.version;
    versionEl.textContent = String(data.version);
  }
  renderItems(data.items);
}

async function confirmItem(id) {
  await fetch("/api/coordinator/confirm", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ id }),
  });
  await syncRound();
}

document.getElementById("bump-version").addEventListener("click", async () => {
  await fetch("/api/coordinator/bump", { method: "POST" });
  await syncRound();
});

// 筛选变化：重新拉取当前版本数据；待确认条目仍停留在待确认区。
filterEl.addEventListener("change", syncRound);

// ========== 草稿（只读展示，协调器不影响） ==========
async function loadDrafts() {
  const res = await fetch("/api/drafts");
  const data = await res.json();
  const ul = document.getElementById("draft-list");
  ul.textContent = "";
  for (const d of data.drafts) {
    const li = document.createElement("li");
    li.textContent = d;
    ul.appendChild(li);
  }
}

// ========== 弹层按钮 ==========
document.getElementById("open-modal").addEventListener("click", () => {
  pushLayer("modal", document.getElementById("modal"));
});
document.getElementById("open-drawer").addEventListener("click", () => {
  pushLayer("drawer", document.getElementById("drawer"));
});
document.getElementById("close-modal").addEventListener("click", () => closeLayer("modal"));
document.getElementById("close-drawer").addEventListener("click", () => closeLayer("drawer"));

// ========== 初始化 ==========
document.getElementById("filler-text").textContent =
  "用于撑高页面以产生纵向滚动条。".repeat(120);
renderLockStatus();
loadDrafts();
syncRound();
