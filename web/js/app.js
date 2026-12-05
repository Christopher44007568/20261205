import { AccessibilityAnnouncer, Priority } from './announcer.js';
import { createLiveRegions } from './live-region.js';
import { renderBatchList, BatchRenderError } from './batch-renderer.js';
import { api } from './api-client.js';

const $ = (id) => document.getElementById(id);

const regionRoot = $('live-regions');
const liveRegion = createLiveRegions(regionRoot);
const announcer = new AccessibilityAnnouncer({ liveRegion, locale: 'en' });

const state = {
  filterCount: 0,
  lastBatch: null,
  attempt: 1,
};

function logSpeech(text, priority) {
  const item = document.createElement('li');
  item.textContent = text;
  if (priority >= Priority.ERROR) item.classList.add('error');
  $('speech-log').appendChild(item);
}

const originalSpeak = liveRegion.speak.bind(liveRegion);
liveRegion.speak = (text, priority) => {
  originalSpeak(text, priority);
  logSpeech(text, priority);
};

function setStatus(text) {
  $('business-status').textContent = text;
}

// Locale switching ---------------------------------------------------------

$('locale-select').addEventListener('change', (event) => {
  const locale = event.target.value;
  document.documentElement.lang = locale;
  announcer.setLocale(locale);
  setStatus(`locale → ${locale}`);
});

// On/off switch: business operations keep running either way. ---------------

$('announce-toggle').addEventListener('change', (event) => {
  announcer.setEnabled(event.target.checked);
  setStatus(event.target.checked ? 'announcements on' : 'announcements off (business ops unaffected)');
});

// Page visibility -----------------------------------------------------------

$('hide-toggle').addEventListener('click', () => {
  const willHide = $('hide-toggle').textContent.includes('隐藏');
  announcer.setVisible(!willHide);
  $('hide-toggle').textContent = willHide ? '模拟页面恢复' : '模拟页面隐藏';
  setStatus(willHide ? 'page hidden: speech paused' : 'page visible: resumed');
});

document.addEventListener('visibilitychange', () => {
  announcer.setVisible(document.visibilityState === 'visible');
});

// Buttons -------------------------------------------------------------------

$('save-ok').addEventListener('click', () => {
  announcer.saveSucceeded();
  setStatus('save operation completed');
});

$('save-bad').addEventListener('click', () => {
  announcer.saveFailed('network timeout');
  setStatus('save operation failed (error announcement protected)');
});

$('filter-btn').addEventListener('click', () => {
  state.filterCount += 1;
  announcer.filterApplied(state.filterCount);
  setStatus(`filter count = ${state.filterCount}`);
});

$('rapid-btn').addEventListener('click', () => {
  for (let i = 0; i < 20; i += 1) {
    state.filterCount += 1;
    announcer.filterApplied(state.filterCount);
  }
  setStatus('20 rapid updates fired; only the merged final state is spoken');
});

function paintRecords(records, failureIds) {
  const list = $('record-list');
  renderBatchList(list, records, (node, record) => {
    node.textContent = record;
    node.classList.toggle('failed', failureIds.has(record));
  });
}

async function runBatch(attempt) {
  const recordIds = ['r-1', 'r-2', 'r-3', 'r-4', 'r-5', 'r-6'];
  try {
    const { result } = await api.simulateBatch({
      batchId: 'B-DEMO',
      recordIds,
      attempt,
      locale: announcer.locale,
    });
    const failureIds = new Set(result.failures.map((failure) => failure.id));
    // Atomic swap: a transform failure cannot leave a half-rendered list.
    paintRecords(recordIds, failureIds);
    announcer.batchSummary(result.batchId, result.succeeded, result.failed, result.retryToken);
    if (result.failed > 0) {
      announcer.batchFailed(result.batchId, result.failures[0].reason, result.retryToken);
      $('retry-btn').disabled = false;
    }
    state.lastBatch = result;
    setStatus(`batch ${result.batchId} rendered: ${result.succeeded} ok, ${result.failed} failed`);
  } catch (error) {
    if (error instanceof BatchRenderError) {
      announcer.error('batch rendering aborted; original layout kept');
    } else {
      announcer.error(error.message);
    }
    setStatus(`batch failed: ${error.message}`);
  }
}

$('batch-btn').addEventListener('click', () => {
  state.attempt = 1;
  runBatch(state.attempt);
});

$('retry-btn').addEventListener('click', () => {
  state.attempt += 1;
  // Same deterministic outcome: dedupe must suppress the unchanged old summary.
  runBatch(state.attempt);
});
