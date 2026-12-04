// Versioned serialization for history snapshots.
//
// Envelope (all versions share the outer shape):
//   { format, version, checksum, payload: { state, meta } }
//
// The checksum is SHA-256 over the canonical (stable, sorted-key) JSON of
// `payload`. Any tampering or truncated serialization therefore fails the
// integrity check and is surfaced as a CorruptSnapshotError — the caller is
// expected to keep the broken entry visible but never turn it into a page.

import { stableStringify, sha256Hex, isPlainObject } from './util.js';

export const FORMAT_NAME = 'history-snapshot';
export const CURRENT_VERSION = 3;

export class CorruptSnapshotError extends Error {
	constructor(reason, detail) {
		super(`Corrupt snapshot (${reason})${detail ? `: ${detail}` : ''}`);
		this.name = 'CorruptSnapshotError';
		this.code = 'CORRUPT_SNAPSHOT';
		this.reason = reason;
		this.detail = detail;
	}
}

export async function serializeSnapshot(state, meta) {
	const normalized = normalizeV3State(state);
	const payload = { state: normalized, meta: normalizeMeta(meta) };
	const checksum = await sha256Hex(stableStringify(payload));
	return JSON.stringify({
		format: FORMAT_NAME,
		version: CURRENT_VERSION,
		checksum,
		payload,
	});
}

// Build an envelope at a specific schema version. The state is kept in that
// version's native shape and only migrated when parsed back. Exported for
// tests and for the in-app "import legacy sample" action.
export async function buildEnvelopeAtVersion(version, state, meta) {
	if (!Number.isInteger(version) || version < 1 || version > CURRENT_VERSION) {
		throw new CorruptSnapshotError('unsupported-version', String(version));
	}
	const payload = { state, meta: normalizeMeta(meta) };
	const checksum = await sha256Hex(stableStringify(payload));
	return { format: FORMAT_NAME, version, checksum, payload };
}

export async function parseSnapshot(rawText) {
	let envelope;
	try {
		envelope = JSON.parse(rawText);
	} catch (err) {
		throw new CorruptSnapshotError('invalid-json', err.message);
	}

	if (!isPlainObject(envelope)) {
		throw new CorruptSnapshotError('invalid-envelope', 'root is not an object');
	}
	if (envelope.format !== FORMAT_NAME) {
		throw new CorruptSnapshotError('unknown-format', String(envelope.format));
	}
	const version = envelope.version;
	if (!Number.isInteger(version) || version < 1 || version > CURRENT_VERSION) {
		throw new CorruptSnapshotError('unsupported-version', String(version));
	}
	if (typeof envelope.checksum !== 'string' || !envelope.checksum) {
		throw new CorruptSnapshotError('missing-checksum');
	}
	if (!isPlainObject(envelope.payload)) {
		throw new CorruptSnapshotError('invalid-payload');
	}

	const actual = await sha256Hex(stableStringify(envelope.payload));
	if (actual !== envelope.checksum) {
		throw new CorruptSnapshotError('checksum-mismatch', 'serialized state was modified or truncated');
	}

	let state;
	try {
		state = migrateUp(envelope.payload.state, version);
	} catch (err) {
		throw new CorruptSnapshotError('migration-failed', err.message);
	}
	const meta = validateMeta(envelope.payload.meta);

	return {
		version,
		migratedFrom: version < CURRENT_VERSION ? version : null,
		state,
		meta,
		checksum: envelope.checksum,
	};
}

function migrateUp(state, fromVersion) {
	if (!isPlainObject(state)) {
		throw new Error('state must be an object');
	}
	let current = state;
	if (fromVersion === 1) {
		current = migrateV1ToV2(current);
		fromVersion = 2;
	}
	if (fromVersion === 2) {
		current = migrateV2ToV3(current);
		fromVersion = 3;
	}
	if (fromVersion !== 3) {
	throw new Error(`no migration path from version ${fromVersion}`);
	}
	return normalizeV3State(current);
}

// v1 stored collapsed component ids; v2 switched to an expanded map.
function migrateV1ToV2(state) {
	const collapsed = Array.isArray(state.collapsedIds) ? state.collapsedIds : [];
	const expanded = {};
	for (const id of collapsed) {
		if (typeof id === 'string') expanded[id] = false;
	}
	return {
		route: state.route,
		query: state.query ?? {},
		filters: state.filters ?? {},
		expanded,
		data: isPlainObject(state.data) ? state.data : {},
		dataVersion: Number.isFinite(state.dataVersion) ? state.dataVersion : 0,
	};
}

// v3 renames `data` to `localData` and stores expanded component ids as a
// sorted string array instead of a boolean map.
function migrateV2ToV3(state) {
	const expandedMap = isPlainObject(state.expanded) ? state.expanded : {};
	const expanded = Object.keys(expandedMap)
		.filter((id) => expandedMap[id] === true)
		.sort();
	return {
		route: state.route,
		query: state.query ?? {},
		filters: state.filters ?? {},
		expanded,
		localData: isPlainObject(state.data) ? state.data : {},
		dataVersion: Number.isFinite(state.dataVersion) ? state.dataVersion : 0,
	};
}

function normalizeV3State(state) {
	if (!isPlainObject(state)) {
		throw new CorruptSnapshotError('invalid-state', 'state is not an object');
	}
	if (typeof state.route !== 'string' || !state.route.startsWith('/')) {
		throw new CorruptSnapshotError('invalid-state', 'route must be a path starting with /');
	}
	const query = normalizeStringMap(state.query, 'query');
	const filters = normalizeFilters(state.filters);
	const expanded = normalizeStringArray(state.expanded, 'expanded');
	const localData = isPlainObject(state.localData) ? state.localData : {};
	if (!Number.isInteger(state.dataVersion) || state.dataVersion < 0) {
		throw new CorruptSnapshotError('invalid-state', 'dataVersion must be a non-negative integer');
	}
	return { route: state.route, query, filters, expanded, localData, dataVersion: state.dataVersion };
}

function normalizeStringMap(value, field) {
	if (!isPlainObject(value)) {
		throw new CorruptSnapshotError('invalid-state', `${field} must be an object`);
	}
	const out = {};
	for (const [key, val] of Object.entries(value)) {
		if (typeof val !== 'string' && typeof val !== 'number' && typeof val !== 'boolean') {
			throw new CorruptSnapshotError('invalid-state', `${field}.${key} must be a primitive`);
		}
		out[key] = String(val);
	}
	return out;
}

function normalizeFilters(value) {
	if (!isPlainObject(value)) {
		throw new CorruptSnapshotError('invalid-state', 'filters must be an object');
	}
	const out = {};
	for (const [key, val] of Object.entries(value)) {
		if (Array.isArray(val)) {
			if (!val.every((item) => isPrimitive(item))) {
				throw new CorruptSnapshotError('invalid-state', `filters.${key} contains non-primitive items`);
			}
			out[key] = [...val];
		} else if (isPrimitive(val)) {
			out[key] = val;
		} else {
			throw new CorruptSnapshotError('invalid-state', `filters.${key} must be a primitive or array`);
		}
	}
	return out;
}

function normalizeStringArray(value, field) {
	if (!Array.isArray(value) || !value.every((item) => typeof item === 'string')) {
		throw new CorruptSnapshotError('invalid-state', `${field} must be a string array`);
	}
	return [...value].sort();
}

function isPrimitive(value) {
	return value === null || ['string', 'number', 'boolean'].includes(typeof value);
}

function normalizeMeta(meta) {
	if (!isPlainObject(meta)) throw new CorruptSnapshotError('invalid-meta');
	return {
		id: String(meta.id ?? ''),
		origin: String(meta.origin ?? 'unknown'),
		tabId: String(meta.tabId ?? 'unknown-tab'),
		label: String(meta.label ?? '未命名快照'),
		createdAt: String(meta.createdAt ?? new Date().toISOString()),
	};
}

function validateMeta(meta) {
	const normalized = normalizeMeta(meta);
	if (!normalized.id || !normalized.createdAt) {
		throw new CorruptSnapshotError('invalid-meta', 'id and createdAt are required');
	}
	return normalized;
}
