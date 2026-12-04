export function memoryStorage() {
	const map = new Map();
	return {
		getItem: (key) => (map.has(key) ? map.get(key) : null),
		setItem: (key, value) => map.set(key, String(value)),
		removeItem: (key) => map.delete(key),
		clear: () => map.clear(),
		_dump: () => map,
	};
}

export function sampleState(overrides = {}) {
	return {
		route: '/orders',
		query: { sort: 'createdAt', page: '2' },
		filters: { status: ['open', 'pending'], keyword: 'invoice' },
		expanded: ['panel-orders', 'panel-reports'],
		localData: {
			'note-1': { id: 'note-1', text: 'alpha' },
			'note-2': { id: 'note-2', text: 'beta' },
		},
		dataVersion: 3,
		...overrides,
	};
}

export function sampleMeta(overrides = {}) {
	return {
		id: 'snap-test-1',
		origin: 'unit-test',
		tabId: 'tab-test',
		label: '测试快照',
		createdAt: '2026-12-05T08:00:00.000Z',
		...overrides,
	};
}
