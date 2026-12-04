// Live in-memory application state for the demo page.
// State is deliberately split into the same five sections that snapshots use:
// route, query, filters, expanded components, and local business data.

import { shortId } from './util.js';

export const ROUTES = ['/orders', '/customers', '/reports'];

export function createInitialState() {
	return {
		route: '/orders',
		query: { sort: 'createdAt', page: '1' },
		filters: { status: ['open'], keyword: '' },
		expanded: ['panel-orders'],
		localData: {
			'note-1': { id: 'note-1', text: '优先跟进大客户', updatedAt: Date.now() },
		},
		dataVersion: 1,
	};
}

export class AppState {
	constructor(tabId, storage) {
		this.tabId = tabId;
		this.storage = storage;
		this.state = createInitialState();
		this.listeners = new Set();
	}

	subscribe(listener) {
		this.listeners.add(listener);
		return () => this.listeners.delete(listener);
	}

	emit(change) {
		for (const listener of this.listeners) listener(this.state, change);
	}

	setRoute(route) {
		if (!ROUTES.includes(route)) return;
		this.state.route = route;
		this.syncHash();
		this.emit({ section: 'route' });
	}

	setQueryParam(key, value) {
		this.state.query = { ...this.state.query, [key]: String(value) };
		this.syncHash();
		this.emit({ section: 'query' });
	}

	removeQueryParam(key) {
		const query = { ...this.state.query };
		delete query[key];
		this.state.query = query;
		this.syncHash();
		this.emit({ section: 'query' });
	}

	toggleFilterStatus(value) {
		const current = new Set(this.state.filters.status ?? []);
		if (current.has(value)) current.delete(value);
		else current.add(value);
		this.state.filters = { ...this.state.filters, status: [...current] };
		this.emit({ section: 'filters' });
	}

	setFilterKeyword(keyword) {
		this.state.filters = { ...this.state.filters, keyword };
		this.emit({ section: 'filters' });
	}

	toggleExpanded(componentId) {
		const set = new Set(this.state.expanded);
		if (set.has(componentId)) set.delete(componentId);
		else set.add(componentId);
		this.state.expanded = [...set].sort();
		this.emit({ section: 'expanded' });
	}

	// "Business data" produced after a snapshot: bumping the version lets the
	// restore flow refuse to overwrite it.
	addLocalNote(text) {
		const id = shortId('note');
		this.state.localData = {
			...this.state.localData,
			[id]: { id, text, updatedAt: Date.now() },
		};
		this.state.dataVersion += 1;
		this.emit({ section: 'localData' });
	}

	removeLocalNote(id) {
		const localData = { ...this.state.localData };
		delete localData[id];
		this.state.localData = localData;
		this.state.dataVersion += 1;
		this.emit({ section: 'localData' });
	}

	replaceState(next, change) {
		this.state = {
			route: next.route,
			query: next.query,
			expanded: [...next.expanded].sort(),
			filters: next.filters,
			localData: next.localData,
			dataVersion: next.dataVersion,
		};
		this.syncHash();
		this.emit(change ?? { section: 'restore' });
	}

	snapshot() {
		return structuredClone(this.state);
	}

	syncHash() {
		const params = new URLSearchParams(this.state.query);
		const hash = `#${this.state.route}?${params.toString()}`;
		if (this.storage && globalThis.location?.hash !== hash) {
			try {
				history.replaceState(null, '', hash);
			} catch {
				// Node test environment: ignore history writes.
			}
		}
	}
}
