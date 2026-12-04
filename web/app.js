"use strict";

/* 视图切换编排器:单调递增 token 保证“只有最后一次提交生效”,
 * 旧切换的 animationend / finished 回调在提交前必须校验 token。 */
const orchestrator = {
  seq: 0,
  currentView: "list",
  currentKey: null,
  listScrollY: 0,
  lastCardKey: null,
  pendingServerIds: new Set(),
  get nativeSupported() {
    return typeof document.startViewTransition === "function";
  },
};

const views = {
  list: document.getElementById("view-list"),
  detail: document.getElementById("view-detail"),
  edit: document.getElementById("view-edit"),
};

const statusLine = document.getElementById("status-line");
const modeBadge = document.getElementById("transition-mode");
modeBadge.textContent = orchestrator.nativeSupported ? "原生 View Transition" : "静态降级";

function setStatus(msg) {
  statusLine.textContent = `[#${orchestrator.seq}] ${msg}`;
}

async function api(path, options) {
  const res = await fetch(path, options);
  return res.json();
}

async function beginServerTransition(token, view, recordKey) {
  try {
    const data = await api("/api/transitions", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ view, recordKey }),
    });
    if (token !== orchestrator.seq) {
      // 旧切换:立即取消,不允许占用服务端记录。
      api(`/api/transitions/${data.id}/cancel`, { method: "POST" });
      return null;
    }
    orchestrator.pendingServerIds.add(data.id);
    return data.id;
  } catch {
    return null;
  }
}

function afterCommit(targetView) {
  if (targetView === "list") {
    window.scrollTo(0, orchestrator.listScrollY);
    if (orchestrator.lastCardKey) {
      const card = document.querySelector(`.card[data-key="${orchestrator.lastCardKey}"]`);
      if (card) card.focus();
    }
  } else {
    window.scrollTo(0, 0);
    const backBtn = views[targetView].querySelector(".nav-btn");
    if (backBtn) backBtn.focus();
  }
}

function fillRecord(viewName, rec) {
  if (viewName === "detail") {
    document.getElementById("detail-title").textContent = rec.title;
    document.getElementById("detail-body").textContent = rec.body;
    document.getElementById("detail-status").textContent = rec.status;
    document.getElementById("detail-updated").textContent = rec.updatedAt;
  } else if (viewName === "edit") {
    document.getElementById("edit-title").value = rec.title;
    document.getElementById("edit-body").value = rec.body;
  }
}

const CARD_KEYS = ["alpha", "beta", "gamma", "delta", "epsilon", "zeta"];

async function renderList() {
  const listEl = document.getElementById("card-list");
  const records = await Promise.all(CARD_KEYS.map((k) => api(`/api/records/${k}`)));
  for (const rec of records) {
    const card = document.createElement("button");
    card.type = "button";
    card.className = "card";
    card.dataset.key = rec.key;
    card.setAttribute("role", "listitem");
    card.innerHTML = `<h3></h3><p></p>`;
    card.querySelector("h3").textContent = rec.title;
    card.querySelector("p").textContent = rec.body.slice(0, 24) + "…";
    card.addEventListener("click", () => {
      orchestrator.lastCardKey = rec.key;
      switchView("detail", { recordKey: rec.key, sourceEl: card });
    });
    listEl.appendChild(card);
  }
}

document.getElementById("btn-back").addEventListener("click", () => history.back());
document.getElementById("btn-edit").addEventListener("click", () => {
  switchView("edit", { recordKey: orchestrator.currentKey });
});
document.getElementById("btn-back-edit").addEventListener("click", () => history.back());
document.getElementById("btn-save").addEventListener("click", () => history.back());

window.addEventListener("popstate", (e) => {
  const state = e.state || { view: "list", key: null };
  switchView(state.view, { recordKey: state.key, push: false });
});

/* 关闭页面时清理服务端未完成的切换记录。 */
window.addEventListener("pagehide", () => {
  if (orchestrator.pendingServerIds.size > 0) {
    navigator.sendBeacon("/api/cleanup");
  }
});

history.replaceState({ view: "list", key: null }, "", "#list");
renderList();

function commitServerTransition(token, serverId) {
  if (serverId == null) return;
  orchestrator.pendingServerIds.delete(serverId);
  if (token !== orchestrator.seq) {
    api(`/api/transitions/${serverId}/cancel`, { method: "POST" });
    return;
  }
  api(`/api/transitions/${serverId}/commit`, { method: "POST" });
}

function cancelServerTransition(serverId) {
  if (serverId == null) return;
  orchestrator.pendingServerIds.delete(serverId);
  api(`/api/transitions/${serverId}/cancel`, { method: "POST" });
}

/* 只有 token 仍为最新时才允许隐藏/显示内容,
 * 防止旧切换的动画结束事件把新视图重新隐藏。 */
function applyFinalDOM(token, targetView) {
  if (token !== orchestrator.seq) return false;
  for (const [name, el] of Object.entries(views)) {
    el.hidden = name !== targetView;
  }
  orchestrator.currentView = targetView;
  return true;
}

function clearMorphFlags() {
  document.querySelectorAll(".morph-source").forEach((el) => {
    el.classList.remove("morph-source");
  });
}

async function switchView(targetView, opts = {}) {
  const token = ++orchestrator.seq;
  const { recordKey = orchestrator.currentKey, sourceEl = null, push = true } = opts;

  if (orchestrator.currentView === "list" && targetView !== "list") {
    orchestrator.listScrollY = window.scrollY;
  }

  const serverPromise = beginServerTransition(token, targetView, recordKey);

  if (targetView !== "list" && recordKey) {
    const rec = await api(`/api/records/${encodeURIComponent(recordKey)}`);
    if (token !== orchestrator.seq) return; // 已被更新的切换取代
    if (rec.status === "ok") fillRecord(targetView, rec);
    orchestrator.currentKey = recordKey;
  }

  if (push) {
    history.pushState({ view: targetView, key: recordKey }, "", `#${targetView}/${recordKey ?? ""}`);
  }

  clearMorphFlags();
  const targetPanel = views[targetView].querySelector(".panel") || views[targetView];
  if (sourceEl) sourceEl.classList.add("morph-source");
  if (orchestrator.currentView !== "list") targetPanel.classList.add("morph-source");

  const serverId = await serverPromise;
  if (token !== orchestrator.seq) {
    cancelServerTransition(serverId);
    clearMorphFlags();
    return;
  }

  if (orchestrator.nativeSupported) {
    const vt = document.startViewTransition(() => {
      applyFinalDOM(token, targetView);
    });
    vt.finished
      .then(() => {
        // 动画结束事件:仅最新切换允许做收尾。
        if (token !== orchestrator.seq) {
          cancelServerTransition(serverId);
          return;
        }
        clearMorphFlags();
        afterCommit(targetView);
        commitServerTransition(token, serverId);
        setStatus(`已切换到 ${targetView}(原生过渡)`);
      })
      .catch(() => {
        // 过渡被更新的切换跳过:取消对应服务端记录,避免残留。
        cancelServerTransition(serverId);
      });
  } else {
    // 降级:直接进入静态终态,无动画、无闪烁。
    if (applyFinalDOM(token, targetView)) {
      clearMorphFlags();
      afterCommit(targetView);
      commitServerTransition(token, serverId);
      setStatus(`已切换到 ${targetView}(静态降级)`);
    }
  }
}
