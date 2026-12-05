import { escapeHTML } from './core.js';
import { fetchManifest, fetchVersion } from './api.js';
import { loadLocalFontFaces } from './browser-layout.js';
import { cardShell } from './render.js';
import {
  state,
  guard,
  els,
  setNotice,
  readCachedManifest,
  writeCachedManifest,
  renderLate,
} from './app-state.js';
import { runInitialAnalysis, recomputeLanguage, runLateDemo } from './actions.js';

init().catch((error) => {
  setNotice(`初始化失败：${error?.message || error}`, 'error', 0);
});

async function init() {
  try {
    const version = await fetchVersion();
    if (els.serviceVersion) {
      els.serviceVersion.textContent = `${version.service} ${version.data?.serviceVersion ?? ''} · ${version.responseVersion}`;
    }
    if (els.versionPill) {
      els.versionPill.textContent = `${version.requestVersion ?? 'request v1'} / ${version.responseVersion}`;
    }
  } catch {
    if (els.serviceVersion) els.serviceVersion.textContent = 'Go 数据服务版本信息暂不可用';
  }

  let bundle = null;
  try {
    bundle = await fetchManifest();
    writeCachedManifest(bundle);
  } catch (error) {
    bundle = readCachedManifest();
    if (bundle) {
      setNotice(`清单接口加载失败，已使用上次成功缓存保留字体名称和测试字符串上下文：${error.message}`, 'warn', 0);
    } else {
      renderFatalManifestError(error);
      return;
    }
  }

  state.bundle = bundle;
  els.loadContext.textContent =
    `清单 ${bundle.manifest.manifestVersion} · ${bundle.manifest.fonts.length} 个字体条目 · ` +
    `${bundle.strings.languages.length} 种测试语言 · 候选、缺字证据、布局差异分区展示`;
  if (els.versionPill) {
    els.versionPill.textContent = `请求 ${bundle.requestVersion || 'font-fallback-request/1'} / ${bundle.responseVersion || 'font-fallback-response/1'}`;
  }

  els.cards.innerHTML = bundle.strings.languages
    .map((language) => cardShell(language, bundle.manifest.fonts))
    .join('');
  for (const language of bundle.strings.languages) {
    state.drafts.set(language.id, language.text);
  }

  bindEvents();
  renderLate();
  void loadLocalFontFaces(bundle.manifest.fonts).catch(() => null);
  await runInitialAnalysis();
  exposeDebugApi();
}

function renderFatalManifestError(error) {
  els.loadContext.textContent = '本地字体清单加载失败';
  els.cards.innerHTML = `
    <div class="fatal-panel">
      <h2>无法加载本地字体清单</h2>
      <p>${escapeHTML(error?.message || String(error))}</p>
      <p>请从项目根目录启动 Go 服务，并确认 <code>data/font-manifest.json</code> 与 <code>data/test-strings.json</code> 可读。页面不会根据字体名称编造覆盖结论。</p>
      <button type="button" class="btn btn-primary" id="fatal-retry">重试加载</button>
    </div>`;
  document.getElementById('fatal-retry')?.addEventListener('click', () => window.location.reload());
  setNotice('清单加载失败；已保留错误上下文，未进行字体覆盖猜测。', 'error', 0);
}

function bindEvents() {
  els.btnReload.addEventListener('click', () => window.location.reload());
  els.btnLateDemo.addEventListener('click', () => {
    void runLateDemo();
  });
  els.btnClearLate.addEventListener('click', () => {
    state.late = [];
    renderLate();
  });

  els.cards.addEventListener('change', (event) => {
    const select = event.target.closest?.('[data-font-select]');
    if (!select) return;
    const card = select.closest('.lang-card');
    const languageId = card?.dataset.langId;
    if (!languageId) return;
    state.overrides.set(languageId, select.value);
    void recomputeLanguage(languageId, 'font-replacement');
  });

  els.cards.addEventListener('input', (event) => {
    const textarea = event.target.closest?.('[data-text]');
    if (!textarea) return;
    const card = textarea.closest('.lang-card');
    const languageId = card?.dataset.langId;
    if (!languageId) return;
    state.drafts.set(languageId, textarea.value);
    const status = card.querySelector('[data-card-status]');
    if (status) {
      status.textContent = '测试字符串已保留；点击“重算该语言”应用新文本';
      status.dataset.tone = 'muted';
    }
  });

  els.cards.addEventListener('click', (event) => {
    const button = event.target.closest?.('[data-action]');
    if (!button) return;
    const card = button.closest('.lang-card');
    const languageId = card?.dataset.langId;
    if (!languageId) return;

    if (button.dataset.action === 'recheck-language') {
      void recomputeLanguage(languageId, 'manual-recheck');
      return;
    }
    if (button.dataset.action === 'reset-language') {
      state.overrides.delete(languageId);
      const language = state.bundle.strings.languages.find((item) => item.id === languageId);
      const select = card.querySelector('[data-font-select]');
      if (select && language) select.value = language.candidateIds[0];
      void recomputeLanguage(languageId, 'reset-manifest-chain');
    }
  });
}

function exposeDebugApi() {
  window.__FONT_FALLBACK__ = {
    state,
    guard,
    recomputeLanguage,
    runLateDemo,
    getResult: (languageId) => state.results.get(languageId),
    getAllResults: () => Object.fromEntries(state.results),
  };
}
