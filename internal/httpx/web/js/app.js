import { createStore } from "./store.js";
import { renderPreviewLines, affectedLineIndices, labelFor, placeholderFor } from "./preview.js";
import { checkPostal, validateRequired, postalStatusKey } from "./postal.js";
import { beginSwitch, confirmSwitch, cancelSwitch, restoreHeldField, discardHeldField, incompatibleKeys } from "./switch.js";
import { SimulatorClient, createSourceLedger, removeSource, restoreSource, sourcePresent, SOURCE_SIMULATOR, mergeSample } from "./sim-client.js";

const els = {};
let store;
let ledger;
let client;
let lastPostalKey = null;
let previewCache = { regionCode: null, lines: [] };

async function bootstrap() {
  cacheElements();
  ledger = createSourceLedger();
  client = new SimulatorClient();

  const response = await fetch("/api/regions");
  const data = await response.json();
  const initial = data.regions[0];
  store = createStore(initial);
  store.setRegions(data.regions);
  bindEvents();
  store.subscribe(render);
  render(store.state);
}

function cacheElements() {
  for (const id of [
    "region-select", "locale-note", "form-fields", "postal-hint", "preview-box",
    "pending-banner", "holding-panel", "holding-list", "saved-list", "submit-btn",
    "sample-btn", "cancel-sample-btn", "sample-status", "source-panel", "source-state",
    "remove-source-btn", "restore-source-btn", "seed-input",
  ]) {
    els[id] = document.getElementById(id);
  }
}

function bindEvents() {
  els["region-select"].addEventListener("change", onRegionRequest);
  els["form-fields"].addEventListener("input", onFieldInput);
  document.getElementById("confirm-switch-btn").addEventListener("click", onConfirmSwitch);
  document.getElementById("cancel-switch-btn").addEventListener("click", onCancelSwitch);
  els["submit-btn"].addEventListener("click", onSubmit);
  els["sample-btn"].addEventListener("click", onSample);
  els["cancel-sample-btn"].addEventListener("click", onCancelSample);
  els["remove-source-btn"].addEventListener("click", () => {
    removeSource(ledger, SOURCE_SIMULATOR);
    client.cancel();
    render(store.state);
  });
  els["restore-source-btn"].addEventListener("click", () => {
    restoreSource(ledger, SOURCE_SIMULATOR);
    render(store.state);
  });
}

function currentFormat() {
  return store.state.pending ? store.state.pending.target : store.state.regionFormat;
}

function onRegionRequest(event) {
  const target = store.state.regions.find((region) => region.code === event.target.value);
  if (!target || target.code === store.state.regionCode) {
    event.target.value = store.state.regionCode;
    return;
  }
  const pending = beginSwitch(store.state, target);
  store.patch({ pending });
}

function onConfirmSwitch() {
  const pending = store.state.pending;
  const next = confirmSwitch(store.state, pending, pending.target);
  lastPostalKey = null;
  previewCache = { regionCode: null, lines: [] };
  next.locale = pending.target.locale;
  store.patch(next);
  store.setNotice(`Switched to ${next.regionFormat.name}; incompatible fields moved to the recoverable area.`);
}

function onCancelSwitch() {
  const next = cancelSwitch(store.state, store.state.pending);
  els["region-select"].value = next.regionCode;
  previewCache = { regionCode: null, lines: [] };
  store.patch(next);
  store.setNotice("Region switch canceled; original layout and data restored.");
}

function onFieldInput(event) {
  const input = event.target;
  store.setField(input.dataset.key, input.value);
  if (input.dataset.key === store.state.regionFormat.postal.key) {
    renderPostalHint();
  }
}

async function onSubmit() {
  if (store.state.pending) {
    store.setNotice("Confirm or cancel the pending region switch before submitting.");
    return;
  }
  const result = validateRequired(store.state.regionFormat, store.state.values);
  if (!result.valid) {
    store.setNotice(`Cannot submit: ${result.errors.length} field issue(s) remain.`);
    renderErrors(result.errors);
    return;
  }
  const response = await fetch("/api/validate", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ region: store.state.regionCode, values: store.state.values }),
  });
  const serverResult = await response.json();
  if (!serverResult.valid) {
    renderErrors(serverResult.errors);
    store.setNotice("Server rejected the address; missing required data must be filled, not defaulted.");
    return;
  }
  store.saveAddress({ region: store.state.regionCode, values: { ...store.state.values } });
  store.setNotice("Address confirmed and saved. Confirmed addresses are never overwritten.");
}

async function onSample() {
  const format = currentFormat();
  const seed = els["seed-input"].value.trim();
  store.patch({ sampleMeta: null });
  els["sample-status"].textContent = "Requesting sample…";
  const outcome = await client.fetchSample(ledger, format.code, seed);
  if (outcome.status === "missing") {
    store.setNotice("Sample source removed: dependent records wait for restoration; no defaults fabricated.");
  } else if (outcome.status === "canceled") {
    store.setNotice("Sample request canceled independently.");
  } else if (outcome.status === "error") {
    store.setNotice(`Sample failed: ${outcome.message}`);
  } else {
    const merged = mergeSample(store.state.values, outcome.result.values);
    store.patch({ values: merged.values, sampleMeta: { ...outcome.result, applied: merged.applied, skipped: merged.skipped } });
    store.setNotice(`Sample ${outcome.result.checksum} loaded; applied ${merged.applied.length}, preserved ${merged.skipped.length} user field(s).`);
  }
  render(store.state);
}

function onCancelSample() {
  if (client.cancel()) store.setNotice("Canceling in-flight sample request…");
}

function render(state) {
  if (!state.regionFormat) return;
  const format = currentFormat();
  renderRegionSelect(state, format);
  renderFields(state, format);
  renderPreview(state, format, state.lastChangedKeys);
  renderPending(state);
  renderHolding(state);
  renderSaved(state);
  renderSources();
  renderSampleControls(state);
  renderPostalHint();
}

function renderRegionSelect(state, format) {
  if (els["region-select"].options.length !== state.regions.length) {
    els["region-select"].innerHTML = state.regions
      .map((region) => `<option value="${region.code}">${region.name} (${region.dir.toUpperCase()})</option>`)
      .join("");
  }
  els["region-select"].value = format.code;
  els["locale-note"].textContent = `Locale ${format.locale.toUpperCase()} · ${format.dir.toUpperCase()}`;
  document.documentElement.lang = format.locale;
  document.documentElement.dir = format.dir;
}

// Keyed DOM nodes: reordering fields reuses the same <input>, so cursor,
// value, and element direction (dir) survive layout changes.
function renderFields(state, format) {
  const fragment = document.createDocumentFragment();
  const existing = new Map();
  els["form-fields"].querySelectorAll("[data-row]").forEach((row) => existing.set(row.dataset.row, row));

  for (const field of format.fields) {
    let row = existing.get(field.key);
    if (!row) row = buildRow(field, format);
    row.querySelector(".field-label").innerHTML =
      `${labelFor(field, state.locale)}${field.required ? ` <span class="req" aria-label="required">*</span>` : ""}`;
    const input = row.querySelector("input");
    input.placeholder = placeholderFor(field, state.locale);
    // Input direction follows the region, but never transforms the value.
    input.dir = format.dir;
    if (input.value !== (state.values[field.key] ?? "")) input.value = state.values[field.key] ?? "";
    fragment.appendChild(row);
  }
  els["form-fields"].innerHTML = "";
  els["form-fields"].appendChild(fragment);
}

function buildRow(field, format) {
  const row = document.createElement("div");
  row.className = "field-row";
  row.dataset.row = field.key;
  row.innerHTML = `
    <label class="field-label" for="input-${field.key}"></label>
    <input id="input-${field.key}" data-key="${field.key}" autocomplete="off" dir="${format.dir}" />
    <span class="field-error" data-error="${field.key}"></span>`;
  return row;
}

function renderPreview(state, format, changedKeys) {
  els["preview-box"].dir = format.dir;
  els["preview-box"].lang = format.locale;
  const regionChanged = previewCache.regionCode !== format.code;
  if (regionChanged) {
    previewCache = { regionCode: format.code, lines: renderPreviewLines(format, state.values) };
  } else {
    // Only recompute lines touched by the changed fields; others stay as-is.
    const nextLines = renderPreviewLines(format, state.values);
    for (const index of affectedLineIndices(format, changedKeys ?? Object.keys(state.values))) {
      previewCache.lines[index] = nextLines[index];
    }
  }
  els["preview-box"].textContent = previewCache.lines.some((line) => line.length > 0)
    ? previewCache.lines.filter((line) => line.length > 0).join("\n")
    : "Local address preview appears here as you type.";
}

function renderPostalHint() {
  const format = currentFormat();
  const key = postalStatusKey(format);
  if (key !== lastPostalKey) {
    const rule = format.postal;
    els["postal-hint"].dataset.pattern = rule.pattern;
    els["postal-hint"].textContent = rule.required
      ? `Required · pattern ${rule.pattern} · example ${rule.example}`
      : `Optional · pattern ${rule.pattern} · example ${rule.example}`;
    lastPostalKey = key;
  }
  const result = checkPostal(format, store.state.values[format.postal.key]);
  const input = els["form-fields"].querySelector(`input[data-key="${format.postal.key}"]`);
  if (input) input.classList.toggle("invalid", !result.valid);
}

function renderPending(state) {
  const banner = els["pending-banner"];
  els["submit-btn"].disabled = Boolean(state.pending);
  if (!state.pending) {
    banner.hidden = true;
    return;
  }
  const keys = incompatibleKeys(state.regionFormat, state.pending.target);
  banner.hidden = false;
  banner.querySelector(".pending-text").textContent =
    `Pending switch to ${state.pending.target.name}. ${keys.length} field(s) leave the layout and wait in the recoverable area. Nothing is submitted until you confirm.`;
}

function renderHolding(state) {
  const entries = Object.entries(state.holding);
  els["holding-panel"].hidden = entries.length === 0;
  els["holding-list"].innerHTML = entries.map(([key, item]) => {
    const restorable = state.regionFormat.fields.some((field) => field.key === key);
    return `<li data-held="${key}">
      <code>${key}</code> <span dir="auto">${escapeHTML(item.value)}</span>
      <small>from ${item.originRegion}</small>
      <button data-restore="${key}" ${restorable ? "" : "disabled"}>Restore</button>
      <button data-discard="${key}">Discard</button>
    </li>`;
  }).join("");
  els["holding-list"].querySelectorAll("[data-restore]").forEach((button) => {
    button.addEventListener("click", () => {
      const result = restoreHeldField(state, button.dataset.restore);
      if (result) {
        store.patch(result);
        store.setNotice(`Recovered field "${button.dataset.restore}" with its original value.`);
      }
    });
  });
  els["holding-list"].querySelectorAll("[data-discard]").forEach((button) => {
    button.addEventListener("click", () => {
      store.patch(discardHeldField(state, button.dataset.discard));
    });
  });
}

function renderSaved(state) {
  els["saved-list"].innerHTML = state.saved.map((entry, index) =>
    `<li><strong>#${index + 1} · ${entry.region}</strong> <time>${entry.at}</time>
      <pre dir="auto">${escapeHTML(JSON.stringify(entry.values, null, 2))}</pre></li>`).join("");
}

function renderSources() {
  const present = sourcePresent(ledger, SOURCE_SIMULATOR);
  els["source-state"].textContent = present
    ? "Go simulator connected"
    : "Go simulator removed — dependent records blocked, waiting for restoration";
  els["source-state"].classList.toggle("missing", !present);
  els["sample-btn"].disabled = !present || client.inFlight;
  els["remove-source-btn"].disabled = !present;
  els["restore-source-btn"].disabled = present;
}

function renderSampleControls(state) {
  els["cancel-sample-btn"].disabled = !client.inFlight;
  if (state.sampleMeta) {
    els["sample-status"].textContent =
      `seed=${state.sampleMeta.seed} · checksum=${state.sampleMeta.checksum} · applied=${state.sampleMeta.applied.length} · preserved=${state.sampleMeta.skipped.length}`;
  } else if (!client.inFlight && els["sample-status"].textContent === "Requesting sample…") {
    els["sample-status"].textContent = "";
  }
  if (state.notice) {
    document.getElementById("notice-bar").textContent = state.notice;
  }
}

function renderErrors(errors) {
  els["form-fields"].querySelectorAll(".field-error").forEach((node) => {
    node.textContent = "";
  });
  for (const error of errors) {
    const node = els["form-fields"].querySelector(`[data-error="${error.key}"]`);
    if (node) node.textContent = error.message;
    const input = els["form-fields"].querySelector(`input[data-key="${error.key}"]`);
    if (input) input.classList.add("invalid");
  }
}

function escapeHTML(value) {
  return value.replace(/[&<>"']/g, (char) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[char]));
}

bootstrap().catch((error) => {
  document.body.insertAdjacentHTML("afterbegin", `<p class="fatal">Failed to start: ${escapeHTML(error.message)}</p>`);
});
