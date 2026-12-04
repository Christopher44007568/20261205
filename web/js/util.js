// Shared low-level helpers used by both the app and the Node test suite.

export function stableStringify(value) {
	return JSON.stringify(sortValue(value));
}

function sortValue(value) {
	if (Array.isArray(value)) {
		return value.map(sortValue);
	}
	if (value && typeof value === 'object') {
	const out = {};
	for (const key of Object.keys(value).sort()) {
			out[key] = sortValue(value[key]);
		}
		return out;
	}
	return value;
}

export async function sha256Hex(text) {
	if (globalThis.crypto?.subtle) {
		const bytes = new TextEncoder().encode(text);
		const digest = await globalThis.crypto.subtle.digest('SHA-256', bytes);
		return [...new Uint8Array(digest)]
			.map((b) => b.toString(16).padStart(2, '0'))
			.join('');
	}
	// Node fallback so the same module can be unit tested without a browser.
	const nodeCrypto = await import('node:crypto');
	return nodeCrypto.createHash('sha256').update(text, 'utf8').digest('hex');
}

export function deepClone(value) {
	return structuredClone(value);
}

export function isPlainObject(value) {
	return value !== null && typeof value === 'object' && !Array.isArray(value);
}

export function formatClock(isoString) {
	if (!isoString) return '';
	const date = new Date(isoString);
	if (Number.isNaN(date.getTime())) return isoString;
	return date.toLocaleString();
}

export function shortId(prefix = 'id') {
	const rand = Math.random().toString(36).slice(2, 8);
	return `${prefix}-${Date.now().toString(36)}-${rand}`;
}
