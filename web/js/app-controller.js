import { createApiClient, ApiError } from './api.js';
import { createFullscreenManager } from './fullscreen.js';
import {
  createFullscreenRun,
  executeFullscreenRun,
  resetFullscreenRun,
  runSummary,
} from './fullscreen-run.js';
import { createNavigationGuard } from './navigation.js';
import { SLIDES, clampPage, nextPage, prevPage } from './slides.js';
import { createStorage } from './storage.js';
import { createTimerState, formatTime, hydrate, pause, resume, snapshot, tick } from './timer.js';
import { renderResultPanel } from './result-view.js';

export function bootApp(doc, windowRef) {
  const storage = createStorage();
  const api = createApiClient('');
  const els = collectElements(doc);
  const guard = createNavigationGuard(1);
  let notesOpen = storage.getNotesOpen();
  let timerState = hydrate(storage.getTimer());
  let run = createFullscreenRun();
  let lastSyncMeta = null;

  const fullscreen = createFullscreenManager(
    doc,
    (active) => syncFullscreenUI(active, 'fullscreenchange 事件'),
    () => log('全屏', '浏览器派发 fullscreenerror，保持非全屏状态'),
  );

  function collectElements(documentRef) {
    const ids = [
      'stage', 'slide', 'pageIndicator', 'restoreBtn', 'prevBtn', 'nextBtn',
      'fullscreenBtn', 'notesBtn', 'timerBtn', 'timerDisplay', 'notesPanel',
      'notesContent', 'resultPanel', 'resultSummary', 'resultSteps',
      'retryBtn', 'resetRunBtn', 'stubStatus', 'syncLog',
    ];
    return Object.fromEntries(ids.map((id) => [id, documentRef.getElementById(id)]));
  }

  function log(topic, message) {
    const item = doc.createElement('li');
    const strong = doc.createElement('strong');
    strong.textContent = `[${topic}] `;
    item.append(strong, doc.createTextNode(message));
    els.syncLog.prepend(item);
  }

  function renderSlide() {
    const slide = SLIDES[guard.page - 1];
    els.slide.innerHTML = '';
    const title = doc.createElement('h2');
    title.textContent = slide.title;
    els.slide.append(title);
    const list = doc.createElement('ul');
    slide.bullets.forEach((text) => {
      const li = doc.createElement('li');
      li.textContent = text;
      list.append(li);
    });
    els.slide.append(list);
    const note = doc.createElement('p');
    note.className = 'slide-note';
    note.textContent = `提示预览：${slide.notes}`;
    els.slide.append(note);
    els.pageIndicator.textContent = `第 ${guard.page} / ${SLIDES.length} 页`;
    els.notesContent.textContent = slide.notes;
    els.prevBtn.disabled = guard.page <= 1;
    els.nextBtn.disabled = guard.page >= SLIDES.length;
  }

  function goTo(page, source) {
    const target = clampPage(page);
    guard.userSelect(target);
    storage.setLastPage(target);
    renderSlide();
    log('页码', `${source} 切换到第 ${target} 页并保存上次页`);
    scheduleSessionSave();
  }

  function goNext() { goTo(nextPage(guard.page), '下一页'); }
  function goPrev() { goTo(prevPage(guard.page), '上一页'); }

  function renderNotes() {
    els.notesPanel.hidden = !notesOpen;
    els.notesBtn.textContent = notesOpen ? '隐藏演讲提示' : '显示演讲提示';
    els.notesBtn.classList.toggle('active', notesOpen);
    els.notesBtn.setAttribute('aria-pressed', String(notesOpen));
  }

  function toggleNotes() {
    notesOpen = !notesOpen;
    storage.setNotesOpen(notesOpen);
    renderNotes();
    log('演讲提示', notesOpen ? '普通模式下打开展示' : '关闭展示');
    scheduleSessionSave();
  }

  function renderTimer() {
    els.timerDisplay.textContent = formatTime(timerState.elapsedMs);
    els.timerDisplay.classList.toggle('paused', timerState.paused);
    els.timerBtn.textContent = timerState.paused ? '恢复计时' : '暂停计时';
    els.timerBtn.classList.toggle('active', timerState.paused);
  }

  function toggleTimer() {
    if (timerState.paused) {
      resume(timerState);
      log('计时', '恢复计时，全屏状态不受影响');
    } else {
      pause(timerState);
      log('计时', '暂停计时，累计时间已冻结');
    }
    storage.setTimer(snapshot(timerState));
    renderTimer();
    scheduleSessionSave();
  }

  function startTicker() {
    windowRef.setInterval(() => {
      const before = timerState.elapsedMs;
      tick(timerState);
      if (timerState.elapsedMs !== before) {
        renderTimer();
        storage.setTimer(snapshot(timerState));
      }
    }, 250);
  }

  function syncFullscreenUI(active, source) {
    els.fullscreenBtn.textContent = active ? '退出全屏' : '进入全屏';
    els.fullscreenBtn.classList.toggle('active', active);
    els.fullscreenBtn.setAttribute('aria-pressed', String(active));
    els.fullscreenBtn.disabled = !fullscreen.isSupported() && !active;
    storage.setFullscreenIntent(active);
    log('全屏同步', `${source} → 当前${active ? '处于' : '已退出'}全屏`);
    scheduleSessionSave();
  }

  let saveTimer = null;
  function scheduleSessionSave() {
    if (saveTimer) clearTimeout(saveTimer);
    saveTimer = setTimeout(persistSession, 400);
  }

  async function persistSession() {
    try {
      const payload = await api.saveSession(buildSessionDoc());
      lastSyncMeta = payload.metadata;
      setStubStatus(payload.metadata?.mode, '会话已同步');
    } catch (error) {
      reportApiError('会话同步', error);
    }
  }

  function buildSessionDoc() {
    return {
      lastPage: guard.page,
      notesOpen,
      timerPaused: timerState.paused,
      elapsedMs: timerState.elapsedMs,
      fullscreen: fullscreen.isActive(),
      updatedAt: new Date().toISOString(),
    };
  }

  function setStubStatus(mode, suffix) {
    const label = { success: '成功', offline: '离线', timeout: '超时' }[mode] || mode || '未知';
    els.stubStatus.textContent = `${label} · ${suffix}`;
    els.stubStatus.className = `stub-status ${mode || ''}`;
    doc.querySelectorAll('.mode-btn').forEach((button) => {
      button.classList.toggle('active', button.dataset.mode === mode);
    });
  }

  function reportApiError(topic, error) {
    if (error instanceof ApiError) {
      const meta = error.metadata
        ? `，requestId=${error.metadata.requestId}，serverTime=${error.metadata.serverTime}`
        : '';
      log(topic, `${error.code}：${error.message}${meta}`);
      if (error.metadata?.mode) setStubStatus(error.metadata.mode, `上次错误：${error.code}`);
    } else {
      log(topic, error.message || String(error));
    }
  }

  return {
    api, storage, els, guard, fullscreen,
    get run() { return run; },
    set run(value) { run = value; },
    get timerState() { return timerState; },
    get notesOpen() { return notesOpen; },
    get lastSyncMeta() { return lastSyncMeta; },
    log, renderSlide, renderNotes, renderTimer, startTicker,
    goNext, goPrev, goTo, toggleNotes, toggleTimer,
    syncFullscreenUI, persistSession, buildSessionDoc,
    setStubStatus, reportApiError, scheduleSessionSave,
  };
}
