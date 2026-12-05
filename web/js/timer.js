// 纯计时逻辑：暂停时冻结累计毫秒，恢复后继续累加，
// 与全屏状态完全解耦，可独立持久化。

export function createTimerState(now = Date.now()) {
  return { elapsedMs: 0, paused: false, pausedAt: null, updatedAt: now };
}

export function tick(state, now = Date.now()) {
  if (state.paused || state.pausedAt !== null) return state;
  const previous = state.updatedAt ?? now;
  state.elapsedMs += Math.max(0, now - previous);
  state.updatedAt = now;
  return state;
}

export function pause(state, now = Date.now()) {
  if (state.paused) return state;
  tick(state, now);
  state.paused = true;
  state.pausedAt = now;
  state.updatedAt = now;
  return state;
}

export function resume(state, now = Date.now()) {
  if (!state.paused) return state;
  state.paused = false;
  state.pausedAt = null;
  state.updatedAt = now;
  return state;
}

export function hydrate(raw, now = Date.now()) {
  if (!raw || !Number.isFinite(raw.elapsedMs)) return createTimerState(now);
  return {
    elapsedMs: Math.max(0, raw.elapsedMs),
    paused: Boolean(raw.paused),
    pausedAt: raw.paused ? now : null,
    updatedAt: now,
  };
}

export function snapshot(state) {
  return {
    elapsedMs: state.elapsedMs,
    paused: state.paused,
    pausedAt: state.pausedAt,
    updatedAt: state.updatedAt,
  };
}

export function formatTime(elapsedMs) {
  const totalSeconds = Math.floor(elapsedMs / 1000);
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  return `${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`;
}
