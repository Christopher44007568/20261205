// 前端持久化。计时器状态与全屏状态使用独立的 key，
// 任何一边的更新都不会覆盖另一边。

const KEYS = Object.freeze({
  LAST_PAGE: 'pc.lastPage',
  NOTES_OPEN: 'pc.notesOpen',
  TIMER: 'pc.timer',
  FULLSCREEN_INTENT: 'pc.fullscreenIntent',
});

function safeStorage() {
  try {
    const probe = '__pc_probe__';
    window.localStorage.setItem(probe, '1');
    window.localStorage.removeItem(probe);
    return window.localStorage;
  } catch {
    return null;
  }
}

export function createStorage() {
  const backend = safeStorage();
  const memory = new Map();

  function read(key) {
    if (backend) return backend.getItem(key);
    return memory.has(key) ? memory.get(key) : null;
  }

  function write(key, value) {
    if (backend) backend.setItem(key, value);
    else memory.set(key, value);
  }

  function readJSON(key, fallback) {
    const raw = read(key);
    if (raw === null) return fallback;
    try {
      return JSON.parse(raw);
    } catch {
      return fallback;
    }
  }

  function writeJSON(key, value) {
    write(key, JSON.stringify(value));
  }

  return {
    getLastPage() {
      const value = Number.parseInt(read(KEYS.LAST_PAGE), 10);
      return Number.isFinite(value) ? value : null;
    },
    setLastPage(page) {
      write(KEYS.LAST_PAGE, String(page));
    },
    getNotesOpen() {
      return read(KEYS.NOTES_OPEN) === 'true';
    },
    setNotesOpen(open) {
      write(KEYS.NOTES_OPEN, String(Boolean(open)));
    },
    getTimer() {
      return readJSON(KEYS.TIMER, null);
    },
    setTimer(timerState) {
      writeJSON(KEYS.TIMER, timerState);
    },
    getFullscreenIntent() {
      return read(KEYS.FULLSCREEN_INTENT) === 'true';
    },
    setFullscreenIntent(intent) {
      write(KEYS.FULLSCREEN_INTENT, String(Boolean(intent)));
    },
    KEYS,
  };
}
