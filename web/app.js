/* UI  wiring：双视图（编辑器 / 预览）同步。
 * 每一轮同步都通过 api.beginExecution() 建立独立执行身份。 */
(function () {
  "use strict";

  const COLOR_LABELS = {
    foreground: "前景色",
    background: "背景色",
    border: "边框",
    focusOutline: "焦点轮廓",
  };

  // 归属身份：首次访问生成并持久化，草稿与主题都挂在该归属下。
  const ownerId =
    localStorage.getItem("hc-owner-id") ||
    (() => {
      const id = HCApi.uuid();
      localStorage.setItem("hc-owner-id", id);
      return id;
    })();

  const api = HCApi.createClient({ ownerId });
  let syncRound = 0;

  const $ = (sel) => document.querySelector(sel);
  const stage = $("#preview-stage");
  const statusLine = $("#status-line");
  const identityBadge = $("#identity-badge");

  function setStatus(msg) {
    statusLine.textContent = msg;
  }

  // 把主题色拆成 6 位 hex + alpha，供颜色控件使用。
  function splitColor(value) {
    const c = HCColor.parseColor(value);
    return { hex: HCColor.toHex(c), alpha: Math.round(c.a * 100) };
  }

  function joinColor(hex, alphaPct) {
    if (alphaPct >= 100) return hex;
    const a = Math.round((alphaPct / 100) * 255).toString(16).padStart(2, "0");
    return hex + a;
  }

  const store = HCState.createStore({
    api,
    storage: localStorage,
    onChange: syncViews,
  });

  // ---------- 双视图同步 ----------
  function syncViews() {
    syncRound += 1;
    const execId = api.beginExecution(); // 新一轮执行：独立身份
    identityBadge.textContent = `第 ${syncRound} 轮 · 执行 ${execId.slice(0, 8)} · 归属 ${ownerId.slice(0, 8)}`;
    const snap = store.snapshot();
    renderEditor(snap);
    renderPreview(snap);
    renderValidation(snap);
  }

  function renderEditor(snap) {
    for (const key of store.COLOR_KEYS) {
      const { hex, alpha } = splitColor(snap.working[key]);
      const colorInput = $(`#color-${key}`);
      const textInput = $(`#text-${key}`);
      const alphaInput = $(`#alpha-${key}`);
      if (document.activeElement !== textInput) textInput.value = snap.working[key];
      colorInput.value = hex;
      alphaInput.value = alpha;
      $(`#alpha-label-${key}`).textContent = alpha + "%";
    }
    $("#btn-exit-preview").disabled = !snap.previewActive;
    $("#btn-preview").disabled = snap.previewActive;
    $("#hc-toggle").checked = snap.hcMode;
  }

  function renderPreview(snap) {
    const t = snap.working;
    const root = stage.style;
    root.setProperty("--fg", t.foreground);
    root.setProperty("--bg", t.background);
    root.setProperty("--border", t.border);
    root.setProperty("--focus", t.focusOutline);
    // 禁用/选中态的最终颜色：透明叠加合成后写入 CSS 变量。
    const disabled = HCValidate.checkState(t, "disabled", snap.hcMode);
    const selected = HCValidate.checkState(t, "selected", snap.hcMode);
    root.setProperty("--disabled-fg", disabled.finalText);
    root.setProperty("--selected-bg", selected.finalSurface);
    stage.classList.toggle("hc", snap.hcMode);

    const swatches = $("#state-swatches");
    swatches.innerHTML = "";
    for (const state of HCValidate.STATES) {
      const r = HCValidate.checkState(t, state, snap.hcMode);
      const div = document.createElement("div");
      div.className = "swatch";
      div.style.background = r.finalSurface;
      div.style.color = r.finalText;
      div.innerHTML = `<div class="name">${state}</div><div>${r.finalText} / ${r.finalSurface}</div>`;
      swatches.appendChild(div);
    }
  }

  function renderValidation(snap) {
    const body = $("#validation-body");
    body.innerHTML = "";
    for (const comp of HCValidate.COMPONENTS) {
      const rows = snap.results[comp.id] || [];
      const rechecked = snap.lastChecked.includes(comp.id);
      rows.forEach((r, i) => {
        const tr = document.createElement("tr");
        if (rechecked) tr.className = "rechecked";
        tr.innerHTML =
          (i === 0 ? `<td rowspan="${rows.length}">${comp.label}</td>` : "") +
          `<td>${r.state}</td><td class="ratio">${r.ratio}:1</td>` +
          `<td class="ratio">≥ ${r.threshold}:1</td>` +
          `<td class="${r.pass ? "pass" : "fail"}">${r.pass ? "通过" : "不达标"}</td>`;
        body.appendChild(tr);
      });
    }
    const names = snap.lastChecked
      .map((id) => (HCValidate.COMPONENTS.find((c) => c.id === id) || {}).label)
      .join("、");
    setStatus(`本轮重新检查：${names || "无"}`);
  }

  // ---------- 颜色控件 ----------
  function buildControls() {
    const host = $("#color-controls");
    for (const key of store.COLOR_KEYS) {
      const row = document.createElement("div");
      row.className = "color-row";
      row.innerHTML =
        `<label for="color-${key}">${COLOR_LABELS[key]}</label>` +
        `<input type="color" id="color-${key}" />` +
        `<input type="text" id="text-${key}" spellcheck="false" />` +
        `<span class="alpha" id="alpha-label-${key}"></span>`;
      host.appendChild(row);
      const alphaRow = document.createElement("div");
      alphaRow.className = "color-row";
      alphaRow.innerHTML =
        `<label for="alpha-${key}">不透明度</label>` +
        `<input type="range" id="alpha-${key}" min="0" max="100" step="1" style="grid-column: 2 / 4" />` +
        `<span></span>`;
      host.appendChild(alphaRow);

      const colorInput = row.querySelector(`#color-${key}`);
      const textInput = row.querySelector(`#text-${key}`);
      const alphaInput = alphaRow.querySelector(`#alpha-${key}`);

      colorInput.addEventListener("input", () => {
        store.setColor(key, joinColor(colorInput.value, +alphaInput.value));
      });
      alphaInput.addEventListener("input", () => {
        store.setColor(key, joinColor(colorInput.value, +alphaInput.value));
      });
      textInput.addEventListener("change", () => {
        if (!store.setColor(key, textInput.value)) {
          setStatus(`颜色无效：${textInput.value}`);
          syncViews();
        }
      });
    }
  }

  // ---------- 事件 ----------
  function bindEvents() {
    $("#hc-toggle").addEventListener("change", (e) => store.setHcMode(e.target.checked));

    $("#btn-preview").addEventListener("click", () => {
      store.enterPreview();
      setStatus("预览中：临时颜色不会写入持久配置");
    });
    $("#btn-exit-preview").addEventListener("click", () => {
      store.exitPreview(); // 丢弃临时颜色，绝不持久化
      setStatus("已退出预览：临时颜色已丢弃");
    });
    $("#btn-commit").addEventListener("click", async () => {
      try {
        await store.commit();
        setStatus("主题已提交并持久化");
      } catch (err) {
        setStatus("提交失败：" + err.message);
      }
    });
    $("#btn-draft").addEventListener("click", async () => {
      try {
        await store.saveDraft();
        setStatus(`草稿已保存（归属 ${ownerId.slice(0, 8)}），可稍后继续处理`);
      } catch (err) {
        setStatus("草稿保存失败：" + err.message);
      }
    });

    $("#btn-export").addEventListener("click", () => {
      const blob = new Blob([store.exportTheme()], { type: "application/json" });
      const a = document.createElement("a");
      a.href = URL.createObjectURL(blob);
      a.download = "hc-theme.json";
      a.click();
      URL.revokeObjectURL(a.href);
    });
    $("#btn-import").addEventListener("click", () => $("#import-file").click());
    $("#import-file").addEventListener("change", async (e) => {
      const file = e.target.files[0];
      if (!file) return;
      const text = await file.text();
      const result = store.importTheme(text);
      setStatus(result.ok ? "导入成功" : `导入失败，已恢复旧主题：${result.error}`);
      e.target.value = "";
    });

    $("#draft-resume").addEventListener("click", () => {
      $("#draft-banner").classList.remove("show");
      setStatus("已载入草稿，继续处理");
    });
    $("#draft-discard").addEventListener("click", async () => {
      try {
        await api.deleteDraft();
      } catch (_) {
        /* 草稿可能已不存在 */
      }
      store.exitPreview();
      $("#draft-banner").classList.remove("show");
      setStatus("草稿已丢弃");
    });
  }

  // ---------- 启动 ----------
  async function boot() {
    buildControls();
    bindEvents();
    store.init();
    try {
      const restored = await store.restore();
      if (restored && restored.resumed === "draft") {
        $("#draft-text").textContent =
          `发现归属 ${String(restored.ownerId).slice(0, 8)} 的未完成草稿` +
          `（${new Date(restored.updatedAt).toLocaleString()}），已载入工作区`;
        $("#draft-banner").classList.add("show");
      }
    } catch (_) {
      setStatus("本地 API 不可达，使用本地存储继续");
    }
  }

  boot();
})();
