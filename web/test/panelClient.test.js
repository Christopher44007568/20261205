import test from 'node:test';
import assert from 'node:assert/strict';
import { PanelClient } from '../js/panelClient.js';

function jsonResponse(payload, ok = true, status = 200) {
	return {
		ok,
		status,
		json: async () => payload,
	};
}

test('successful panel fetch returns data', async () => {
	const client = new PanelClient({
		fetchImpl: async () => jsonResponse({ policy: 'p' }),
	});
	client.beginGeneration();
	const result = await client.fetchPanel();
	assert.equal(result.ok, true);
	assert.equal(result.data.policy, 'p');
});

test('failure response carries an explanatory reason and is not treated as success', async () => {
	const client = new PanelClient({
		fetchImpl: async () =>
			jsonResponse({ error: 'panel_unavailable', reason: 'service down' }, false, 503),
	});
	client.beginGeneration();
	const result = await client.fetchPanel({ fail: true });
	assert.equal(result.ok, false);
	assert.equal(result.status, 503);
	assert.match(result.reason, /service down/);
});

test('independently canceled request reports canceled, not failure', async () => {
	const client = new PanelClient({
		fetchImpl: (url, { signal }) =>
			new Promise((_, reject) => {
				signal.addEventListener('abort', () => {
					const error = new Error('aborted');
					error.name = 'AbortError';
					reject(error);
				});
			}),
	});
	client.beginGeneration();
	const pending = client.fetchPanel();
	const canceled = client.cancelLatest();
	assert.equal(canceled, true);
	const result = await pending;
	assert.equal(result.canceled, true);
	assert.equal(result.ok, false);
});

test('stale generation responses cannot change the restored panel', async () => {
	const ignored = [];
	const client = new PanelClient({
		onIgnored: (info) => ignored.push(info),
		fetchImpl: async () => jsonResponse({ policy: 'old-version' }),
	});
	const firstGeneration = client.beginGeneration();
	const stalePromise = client.fetchPanel();
	// Restore the panel: a new generation invalidates the old request.
	client.beginGeneration();
	const result = await stalePromise;
	assert.equal(result.ignored, true);
	assert.equal(ignored.length, 1);
	assert.equal(ignored[0].generation, firstGeneration);

	const fresh = await client.fetchPanel();
	assert.equal(fresh.ok, true);
});

test('beginGeneration aborts in-flight requests from the prior generation', async () => {
	let aborted = false;
	const client = new PanelClient({
		fetchImpl: (url, { signal }) =>
			new Promise((_, reject) => {
				signal.addEventListener('abort', () => {
					aborted = true;
					const error = new Error('aborted');
					error.name = 'AbortError';
					reject(error);
				});
			}),
	});
	client.beginGeneration();
	const pending = client.fetchPanel();
	client.beginGeneration();
	const result = await pending;
	assert.equal(aborted, true);
	assert.equal(result.canceled, true);
});
