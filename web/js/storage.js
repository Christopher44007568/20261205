// Snapshot repository. All snapshots stay in the browser (localStorage);
// nothing is uploaded. Corrupted entries are quarantined and rendered with a
// clear "unrecoverable" badge instead of being parsed into a live page.

import { serializeSnapshot, parseSnapshot, CorruptSnapshotError } from './codec.js';
import { shortId } from './util.js';

const STORAGE_KEY = 'history-snapshot-differ:v1:index';

export class SnapshotRepository {
	constructor(storage = globalThis.localStorage) {
		this.storage = storage;
	}

	async saveSnapshot(state, metaInput = {}) {
		const entries = this.readIndex();
		const meta = {
			id: metaInput.id ?? shortId('snap'),
			origin: metaInput.origin ?? 'manual',
			tabId: metaInput.tabId ?? 'unknown-tab',
			label: metaInput.label ?? `快照 ${entries.length + 1}`,
			createdAt: metaInput.createdAt ?? new Date().toISOString(),
		};
		const serialized = await serializeSnapshot(state, meta);
		const entry = {
			id: meta.id,
			serialized,
			meta,
			corrupt: false,
			createdAt: meta.createdAt,
		};
		entries.unshift(entry);
		this.writeIndex(entries);
		return entry;
	}

	// Re-parse every stored entry. Good entries get `parsed` attached; bad
	// ones get `corrupt` + `corruptReason` and remain deletable only.
	async listSnapshotsAsync() {
		const entries = this.readIndex();
		const views = [];
		for (const entry of entries) {
			const view = { ...entry };
			try {
				view.parsed = await parseSnapshot(entry.serialized);
				view.corrupt = false;
			} catch (err) {
				view.parsed = null;
				view.corrupt = true;
				view.corruptReason = err instanceof CorruptSnapshotError
					? `${err.reason}${err.detail ? ` (${err.detail})` : ''}`
					: `unknown: ${err.message}`;
			}
			views.push(view);
		}
		return views;
	}

	async getSnapshot(id) {
		const entries = await this.listSnapshotsAsync();
		return entries.find((entry) => entry.id === id) ?? null;
	}

	deleteSnapshot(id) {
		const entries = this.readIndex().filter((entry) => entry.id !== id);
		this.writeIndex(entries);
	}

	clear() {
		this.storage.removeItem(STORAGE_KEY);
	}

	// Accept raw serialized text (e.g. pasted from another tab). A bad blob is
	// stored as a quarantined entry so the user can see and delete it, but it
	// can never be restored as a page.
	async importRaw(serialized, metaInput = {}) {
		let parsed = null;
		let corruptReason = null;
		try {
			parsed = await parseSnapshot(serialized);
		} catch (err) {
			corruptReason = err instanceof CorruptSnapshotError
				? `${err.reason}${err.detail ? ` (${err.detail})` : ''}`
				: err.message;
		}
		const id = shortId('snap');
		const entry = {
			id,
			serialized,
			meta: parsed?.meta ?? {
				id,
				origin: metaInput.origin ?? 'import',
				tabId: metaInput.tabId ?? 'unknown-tab',
				label: '损坏的快照（不可恢复）',
				createdAt: new Date().toISOString(),
			},
			corrupt: parsed === null,
			corruptReason,
			createdAt: new Date().toISOString(),
		};
		const entries = this.readIndex();
		entries.unshift(entry);
		this.writeIndex(entries);
		return entry;
	}

	readIndex() {
		try {
			const raw = this.storage.getItem(STORAGE_KEY);
			if (!raw) return [];
			const parsed = JSON.parse(raw);
			return Array.isArray(parsed) ? parsed : [];
		} catch {
			// Index itself is unreadable: do not throw into the page, start
			// empty but keep the broken blob discoverable via raw storage.
			return [];
		}
	}

	writeIndex(entries) {
		this.storage.setItem(STORAGE_KEY, JSON.stringify(entries));
	}
}
