// Transaction-scoped listener registry. One editor session equals one
// transaction: every DOM/MediaQuery listener registered while the editor is
// open is reclaimed by destroy(), so closing and reopening the editor never
// leaks or double-fires listeners.

export class EditorSession {
  constructor() {
    this.active = true;
    this.registrations = [];
    this.mediaQueries = [];
  }

  // target may be any EventTarget (window, element, AbortSignal-compatible).
  on(target, eventName, handler, options) {
    if (!this.active) throw new Error('session already ended; listeners cannot be added');
    target.addEventListener(eventName, handler, options);
    this.registrations.push({ target, eventName, handler, options });
    return handler;
  }

  // Wraps matchMedia with change tracking so forced-contrast changes trigger
  // exactly one recompute path per open session.
  trackMedia(queryList, handler) {
    if (!this.active) throw new Error('session already ended');
    queryList.addEventListener('change', handler);
    this.mediaQueries.push({ queryList, handler });
    return queryList;
  }

  get listenerCount() {
    return this.registrations.length + this.mediaQueries.length;
  }

  // End the transaction and reclaim every listener.
  destroy() {
    if (!this.active) return 0;
    this.active = false;
    const reclaimed = this.listenerCount;
    for (const { target, eventName, handler, options } of this.registrations) {
      target.removeEventListener(eventName, handler, options);
    }
    for (const { queryList, handler } of this.mediaQueries) {
      queryList.removeEventListener('change', handler);
    }
    this.registrations = [];
    this.mediaQueries = [];
    return reclaimed;
  }
}
