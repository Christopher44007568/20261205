// DraftStore keeps pending debugger work when the user cancels a task.
// Every draft is required to record its owning object (ownerId), so a
// cancelled z-index edit is always traceable back to the element it belonged
// to. Persistence defaults to localStorage and is injectable for testing.

const STORAGE_KEY = 'layerdebug.drafts.v1';

export class DraftStore {
  constructor(storage) {
    this.storage = storage || (typeof localStorage !== 'undefined' ? localStorage : null);
    this.drafts = this._load();
  }

  _load() {
    if (!this.storage) return [];
    try {
      const raw = this.storage.getItem(STORAGE_KEY);
      const parsed = raw ? JSON.parse(raw) : [];
      return Array.isArray(parsed) ? parsed : [];
    } catch {
      return [];
    }
  }

  _persist() {
    if (!this.storage) return;
    this.storage.setItem(STORAGE_KEY, JSON.stringify(this.drafts));
  }

  // Add a cancelled task draft. ownerId is mandatory and identifies the
  // owning page object/element; taskId references the cancelled debugger task.
  addDraft({ taskId, ownerId, ownerLabel, kind, payload, reason }) {
    if (!ownerId) {
      throw new Error('draft must record its owning object (ownerId)');
    }
    const draft = {
      id: `draft-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
      taskId: taskId || null,
      ownerId,
      ownerLabel: ownerLabel || ownerId,
      kind: kind || 'z-index-change',
      payload: payload || {},
      reason: reason || 'cancelled',
      status: 'cancelled',
      createdAt: new Date().toISOString(),
    };
    this.drafts.push(draft);
    this._persist();
    return draft;
  }

  listByOwner(ownerId) {
    return this.drafts.filter((draft) => draft.ownerId === ownerId);
  }

  listAll() {
    return this.drafts.slice();
  }

  remove(id) {
    const before = this.drafts.length;
    this.drafts = this.drafts.filter((draft) => draft.id !== id);
    if (this.drafts.length !== before) this._persist();
    return before !== this.drafts.length;
  }

  clear() {
    this.drafts = [];
    this._persist();
  }
}
