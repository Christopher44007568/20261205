// Sample payloads for the in-app import actions. These let the user see the
// v1/v2 -> v3 migration path and the corrupted-snapshot quarantine without
// touching devtools.

import { stableStringify, sha256Hex } from './util.js';
import { FORMAT_NAME, CURRENT_VERSION } from './codec.js';

export async function buildLegacyV1Sample(meta) {
	// v1 shape: collapsedIds array and a flat `data` bag.
	const payload = {
		state: {
			route: '/customers',
			query: { region: 'north', page: '2' },
			filters: { keyword: 'acme' },
			collapsedIds: ['panel-orders'],
			data: { 'note-legacy': { id: 'note-legacy', text: '来自 v1 快照' } },
			dataVersion: 1,
		},
		meta,
	};
	return envelopeText(1, payload);
}

export async function buildLegacyV2Sample(meta) {
	// v2 shape: expanded boolean map, data bag still named `data`.
	const payload = {
		state: {
			route: '/reports',
			query: { range: '30d' },
			filters: { status: ['closed'] },
			expanded: { 'panel-reports': true, 'panel-orders': false },
			data: { 'note-v2': { id: 'note-v2', text: '来自 v2 快照' } },
			dataVersion: 2,
		},
		meta,
	};
	return envelopeText(2, payload);
}

export async function buildTamperedSample(meta) {
	// Valid checksum at write time, then the route is mutated without
	// recomputing: parse must reject it with checksum-mismatch.
	const payload = {
		state: {
			route: '/orders',
			query: {},
			filters: {},
			expanded: [],
			localData: {},
			dataVersion: 1,
		},
		meta,
	};
	const text = await envelopeText(CURRENT_VERSION, payload);
	const envelope = JSON.parse(text);
	envelope.payload.state.route = '/tampered-by-attacker';
	return JSON.stringify(envelope);
}

export function buildTruncatedSample() {
	return '{"format":"history-snapshot","version":3,"checksum":"deadbeef","payload":{"route":';
}

export async function envelopeText(version, payload) {
	const checksum = await sha256Hex(stableStringify(payload));
	return JSON.stringify({ format: FORMAT_NAME, version, checksum, payload });
}
