import { bootApp } from './app-controller.js';
import { renderResultPanel } from './result-view.js';
import {
  executeFullscreenRun,
  resetFullscreenRun,
} from './fullscreen-run.js';
import { SLIDES, clampPage } from './slides.js';

const app = bootApp(document, window);
const { els, fullscreen, guard } = app;

function refreshResult() {
  renderResultPanel(app.run, els);
}

// ---- 全屏分步执行 -----------------------------------------------------

async function runFullscreenFlow(isRetry = false) {
  if (!isRetry && app.run.status !== 'idle' && app.run.status !== 'failed') {
    app.run = resetFullscreenRun();
  }
  await executeFullscreenRun(app.run, {
    onChange: refreshResult,
    async executeStep(stepId) {
      if (stepId === 'capability') {
        if (!fullscreen.isSupported()) {
          const error = new Error('当前环境不支持 Fullscreen API');
          error.code = 'UNSUPPORTED';
          throw error;
        }
        return 'Fullscreen API 可用，权限将在请求步骤处理';
      }
      if (stepId === 'request') {
        try {
          await fullscreen.enter();
          return fullscreen.isActive() ? '已进入全屏' : '请求已派发，等待 fullscreenchange 确认';
        } catch (error) {
          // 拒绝授权不阻断普通模式：键盘导航与提示依旧可用。
          app.log('全屏', `授权失败但普通模式保持可用：${error.message}`);
          throw error;
        }
      }
      if (stepId === 'sync') {
        try {
          const payload = await app.api.saveSession(app.buildSessionDoc());
          const meta = payload.metadata;
          return `mode=${meta.mode}，requestId=${meta.requestId}，latency=${meta.latencyMs}ms`;
        } catch (error) {
          app.reportApiError('全屏步骤-接口同步', error);
          throw error;
        }
      }
      throw new Error(`未知步骤：${stepId}`);
    },
  });
  refreshResult();
}

async function handleFullscreenButton() {
  if (fullscreen.isActive()) {
    await fullscreen.exit(); // fullscreenchange 负责同步界面
    return;
  }
  await runFullscreenFlow(false);
}

// ---- 恢复上次页（不得覆盖用户后来选择的新页面）------------------------

function restoreLastPage() {
  const saved = app.storage.getLastPage();
  const result = guard.restore(saved === null ? null : clampPage(saved));
  if (result.restored) {
    app.renderSlide();
    app.log('恢复上次页', `恢复到第 ${result.page} 页`);
  } else {
    app.log('恢复上次页', `已跳过：本会话已手动选择第 ${guard.page} 页，恢复不覆盖新选择`);
  }
}

function initialRestore() {
  const saved = app.storage.getLastPage();
  if (saved !== null && !guard.hasUserNavigated) {
    guard.systemSync(clampPage(saved));
    app.log('恢复上次页', `启动时自动恢复到第 ${guard.page} 页`);
  }
}

// ---- 接口桩模式切换 ----------------------------------------------------

document.querySelectorAll('.mode-btn').forEach((button) => {
  button.addEventListener('click', async () => {
    const mode = button.dataset.mode;
    try {
      const payload = await app.api.setMode(mode);
      app.setStubStatus(payload.metadata.mode, '接口桩模式已切换');
      app.log('接口桩', `切换为 ${payload.metadata.mode}，requestId=${payload.metadata.requestId}`);
    } catch (error) {
      app.reportApiError('接口桩切换', error);
    }
  });
});

// ---- 键盘导航：全屏被拒或普通模式下都保持可用 --------------------------

const KEY_HANDLERS = {
  ArrowRight: () => app.goNext(),
  ArrowDown: () => app.goNext(),
  PageDown: () => app.goNext(),
  ' ': () => app.goNext(),
  ArrowLeft: () => app.goPrev(),
  ArrowUp: () => app.goPrev(),
  PageUp: () => app.goPrev(),
  Home: () => app.goTo(1, 'Home 键'),
  End: () => app.goTo(SLIDES.length, 'End 键'),
  n: () => app.toggleNotes(),
  N: () => app.toggleNotes(),
  f: () => handleFullscreenButton(),
  F: () => handleFullscreenButton(),
  t: () => app.toggleTimer(),
  T: () => app.toggleTimer(),
};

document.addEventListener('keydown', (event) => {
  const target = event.target;
  if (target && ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName)) return;
  const handler = KEY_HANDLERS[event.key];
  if (!handler) return;
  event.preventDefault();
  handler();
});

// ---- DOM 按钮接线 ------------------------------------------------------

els.prevBtn.addEventListener('click', app.goPrev);
els.nextBtn.addEventListener('click', app.goNext);
els.fullscreenBtn.addEventListener('click', handleFullscreenButton);
els.notesBtn.addEventListener('click', app.toggleNotes);
els.timerBtn.addEventListener('click', app.toggleTimer);
els.restoreBtn.addEventListener('click', restoreLastPage);
els.retryBtn.addEventListener('click', () => runFullscreenFlow(true));
els.resetRunBtn.addEventListener('click', () => {
  app.run = resetFullscreenRun();
  refreshResult();
  app.log('全屏演示', '已重置整轮结果');
});

// ---- 启动 --------------------------------------------------------------

initialRestore();
app.renderSlide();
app.renderNotes();
app.renderTimer();
app.startTicker();
refreshResult();
app.syncFullscreenUI(fullscreen.isActive(), '启动初始化');

app.api.getMode()
  .then((payload) => app.setStubStatus(payload.metadata.mode, '接口桩当前模式'))
  .catch((error) => app.reportApiError('接口桩初始化', error));

app.api.health().catch(() => {});
