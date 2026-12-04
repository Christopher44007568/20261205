import { api } from './api.js';

// Editor, toolbar and background synchronisation wiring.

export function wireEvents(store) {
  const editor = document.querySelector('#editor');
  editor.addEventListener('input', () => {
    // Instant validation: every keystroke revalidates the active draft only.
    store.editDraft(editor.dataset.key, editor.dataset.locale, editor.value);
  });

  document.querySelector('#defaultSelect').addEventListener('change', (event) => {
    store.setDefaultLocale(event.target.value);
  });

  document.querySelector('#saveBtn').addEventListener('click', async () => {
    const changes = store.collectChanges();
    const status = document.querySelector('#saveStatus');
    if (changes.length === 0) {
      status.textContent = 'Nothing to save.';
      return;
    }
    try {
      const body = await api.commit(store.state.version, store.state.defaultLocale, changes);
      store.markCommitted(body.document);
      status.textContent = `Saved as v${body.document.version}.`;
    } catch (err) {
      if (err.status === 409) {
        // Stale write: keep local uncommitted content; refresh remote data and
        // merge it without clobbering the dirty drafts.
        const latest = await api.getMessages();
        store.applyRemote(latest.document);
        status.textContent = `Conflict (server at v${err.body.currentVersion}); your drafts were kept. Save again.`;
      } else {
        status.textContent = `Save failed: ${err.message}`;
      }
    }
  });

  document.querySelector('#duplicateBtn').addEventListener('click', () => {
    const key = store.state.activeKey;
    const newKey = prompt('New message key:', `${key}.copy`);
    if (!newKey) return;
    if (!store.duplicateMessage(key, newKey)) {
      alert('Key already exists or source missing.');
    }
  });

  document.querySelector('#importBtn').addEventListener('click', () => {
    const raw = prompt('Paste parameter sets JSON (array of {name, params}):');
    if (!raw) return;
    try {
      const sets = JSON.parse(raw);
      if (!Array.isArray(sets)) throw new Error('expected an array');
      store.importParamSets(sets);
      document.querySelector('#saveStatus').textContent = 'Parameter sets imported; affected previews recomputed.';
    } catch (err) {
      alert(`Import failed: ${err.message}`);
    }
  });
}

export function startBackgroundSync(store) {
  // Simulates returning from a background tab. The response is versioned;
  // applyRemote ignores older versions and preserves dirty editor content.
  const tick = async () => {
    try {
      const body = await api.getMessages();
      store.applyRemote(body.document);
    } catch {
      // Transient polling errors must not disturb the editing session.
    }
  };
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') tick();
  });
  setInterval(tick, 15000);
}
