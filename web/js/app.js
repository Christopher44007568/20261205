// Bootstrap: seed state, mount both synced views and the history drawer.

import { mountCalendar } from './calendar.js';
import { mountForm } from './form.js';
import { mountHistory, refreshHistory, replayLegacy } from './history.js';
import { getState, notify, setRange, subscribe } from './state.js';
import { t } from './i18n.js';

function renderChrome() {
  const { locale } = getState();
  document.title = t(locale, 'appTitle');
  document.getElementById('app-title').textContent = t(locale, 'appTitle');
  document.getElementById('history-open').textContent = t(locale, 'history');
  document.getElementById('legacy-replay').textContent = t(locale, 'importLegacy');
}

// Demo seed: a cross-month range so the initial state shows highlighting
// spanning both calendar panels.
function seed() {
  setRange('2026-03-28', '2026-04-05');
}

function wireLegacyReplay() {
  // The demo payload simulates an old on-disk operation. Its owner id is
  // intentionally exposed so it can be flipped to a foreign id to verify
  // the ownership refusal path.
  document.getElementById('legacy-replay').addEventListener('click', async () => {
    const state = getState();
    const foreign = document.getElementById('legacy-foreign').checked;
    await replayLegacy({
      schemaVersion: 1,
      ownerId: foreign ? `not-${state.ownerId}` : state.ownerId,
      startDate: '2026-02-25',
      endDate: '',
      timezone: 'America/New_York',
      locale: state.locale,
    });
  });
}

function init() {
  mountForm();
  mountCalendar();
  mountHistory();
  subscribe(renderChrome);
  seed();
  wireLegacyReplay();
  renderChrome();
  notify();
  refreshHistory();
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', init);
} else {
  init();
}
