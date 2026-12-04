const state = {
  sessionId: null,
  source: "entry-a",
  response: null,
  directions: {},
  hidden: [],
  checkpoints: [],
};

async function api(path, options = {}) {
  const resp = await fetch(path, {
    method: options.method || "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Entry-Source": state.source,
    },
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  const env = await resp.json();
  if (!env.ok) {
    showToast((env.error && env.error.message) || "请求失败", true);
    renderFailedBranches(env.failedBranches);
    throw new Error((env.error && env.error.code) || "error");
  }
  document.getElementById("schemaVersion").textContent = env.schemaVersion;
  document.getElementById("sessionId").textContent = env.sessionId || state.sessionId || "-";
  document.getElementById("stateVersion").textContent = env.version ?? "-";
  document.getElementById("lastSource").textContent = env.source || state.source;
  renderFailedBranches(env.failedBranches);
  return env;
}

function showToast(message, isError = false) {
  let toast = document.querySelector(".toast");
  if (!toast) {
    toast = document.createElement("div");
    toast.className = "toast";
    document.body.appendChild(toast);
  }
  toast.textContent = message;
  toast.classList.toggle("error", isError);
  toast.classList.add("show");
  setTimeout(() => toast.classList.remove("show"), 2600);
}

function renderFailedBranches(branches) {
  const box = document.getElementById("failedBranches");
  if (!branches || branches.length === 0) {
    box.hidden = true;
    box.innerHTML = "";
    return;
  }
  box.hidden = false;
  box.innerHTML =
    "<b>失败分支：</b>" +
    branches
      .map(
        (branch) =>
          `<code>${branch.entryId}</code> 来源=${branch.source}${
            branch.locale ? " 语言=" + branch.locale : ""
          }${branch.resourceKey ? " 键=" + branch.resourceKey : ""} 原因=${branch.reason}`
      )
      .join("<br>");
}

async function init() {
  const env = await api("/api/sessions", { body: window.SAMPLE_DATA });
  state.sessionId = env.sessionId;
  applyCompare(env.data);
  await refreshStatus();
  bindControls();
}

function applyCompare(data) {
  state.response = data;
  state.hidden = data.hiddenLocales || [];
  renderBaseSelect();
  renderStats();
  renderTable();
  renderRtlControls();
}

function sessionPath(suffix) {
  return `/api/sessions/${state.sessionId}${suffix}`;
}

document.addEventListener("DOMContentLoaded", init);
