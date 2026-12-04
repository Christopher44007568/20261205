function bindControls() {
  document.querySelectorAll("button.entry").forEach((button) => {
    button.addEventListener("click", () => {
      state.source = button.dataset.source;
      document.querySelectorAll("button.entry").forEach((item) => {
        item.classList.toggle("active", item === button);
      });
      showToast(`当前操作来源切换为 ${state.source}`);
      refreshStatus();
    });
  });

  document.getElementById("baseSelect").addEventListener("change", async (event) => {
    const env = await api(sessionPath("/base"), {
      body: { baseLocale: event.target.value },
    });
    applyCompare(env.data);
    showToast(`基准语言切换为 ${env.data.baseLocale}，差异统计已重算`);
  });

  document.getElementById("retryBtn").addEventListener("click", async () => {
    try {
      const env = await api(sessionPath("/retry"), { method: "POST", body: {} });
      applyCompare(env.data);
      showToast("本地重试成功");
    } catch (error) {
      showToast("重试失败：" + error.message, true);
    }
  });

  document.getElementById("checkpointBtn").addEventListener("click", async () => {
    const label = `cp-${new Date().toISOString().slice(11, 19)}`;
    await api(sessionPath("/checkpoints"), { body: { label, note: "手动保存" } });
    await refreshStatus();
    showToast(`检查点 ${label} 已保存`);
  });

  document.getElementById("checkpointSelect").addEventListener("change", async (event) => {
    if (!event.target.value) return;
    const env = await api(sessionPath("/restore"), {
      body: { checkpointId: event.target.value },
    });
    applyCompare(env.data);
    await refreshStatus();
    showToast("已恢复到旧检查点，差异仍可追溯到来源条目与资源键");
    event.target.value = "";
  });
}

async function onPatchSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const env = await api(sessionPath("/keys"), {
    body: {
      locale: form.dataset.locale,
      key: form.dataset.key,
      value: form.querySelector("input").value,
    },
  });
  applyCompare(env.data);
  showToast(`仅更新资源键 ${form.dataset.key}（${form.dataset.locale}）`);
}

async function onDirectionChange(event) {
  const locale = event.target.dataset.locale;
  const rtl = event.target.dataset.rtl === "true";
  const env = await api(sessionPath("/directions"), { body: { locale, rtl } });
  state.directions[locale] = env.data.direction;
  renderRtlControls();
  renderTable();
  showToast(`${locale} 预览方向已独立保存为 ${rtl ? "RTL" : "LTR"}`);
}

async function onHideToggle(event) {
  const button = event.currentTarget;
  const locale = button.dataset.locale;
  const currentlyHidden = button.dataset.hidden === "true";
  const hiddenLocales = currentlyHidden
    ? state.hidden.filter((code) => code !== locale)
    : state.hidden.concat(locale);
  const env = await api(sessionPath("/hidden"), { body: { hiddenLocales } });
  applyCompare(env.data.compare);
  showToast(
    currentlyHidden
      ? `已恢复显示 ${locale}，历史结果未被删除`
      : `已隐藏不完整语言 ${locale}，数据仍完整保留`
  );
}

async function refreshStatus() {
  const resp = await fetch(sessionPath(""), {
    headers: { "X-Entry-Source": state.source },
  });
  const env = await resp.json();
  if (!env.ok) return;
  state.directions = env.data.state.directions || {};
  state.checkpoints = env.data.state.checkpoints || [];
  renderFailedBranches(env.data.failedBranches);
  renderCheckpointOptions(state.checkpoints);
  renderHistory(env.data.history || []);
  if (state.response) {
    renderTable();
    renderRtlControls();
  }
}

function renderCheckpointOptions(checkpoints) {
  const select = document.getElementById("checkpointSelect");
  select.innerHTML =
    '<option value="">选择检查点恢复…</option>' +
    checkpoints
      .map(
        (cp) =>
          `<option value="${cp.id}">${escapeHtml(cp.label)} · v${cp.version} · ${escapeHtml(
            cp.baseLocale
          )}</option>`
      )
      .join("");
}

function renderHistory(history) {
  document.getElementById("historyList").innerHTML = history
    .slice()
    .reverse()
    .map((line) => `<li>${escapeHtml(line)}</li>`)
    .join("");
}
