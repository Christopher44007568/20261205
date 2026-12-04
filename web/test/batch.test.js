import test from 'node:test';
import assert from 'node:assert/strict';
import { parseBatchText, validateBatch } from '../js/batch.js';

test('contradictory actions for the same id are rejected, not merged', () => {
	const result = validateBatch([
		{ id: 'r1', action: 'acquire', duration: 600 },
		{ id: 'r1', action: 'release' },
	]);
	assert.equal(result.valid, false);
	assert.equal(result.contradictions.length, 1);
	assert.deepEqual(result.contradictions[0].actions, ['acquire', 'release']);
});

test('identical duplicate items are allowed and flagged by the server as duplicates', () => {
	const result = validateBatch([
		{ id: 'r1', action: 'acquire', duration: 600 },
		{ id: 'r1', action: 'acquire', duration: 600 },
	]);
	assert.equal(result.valid, true);
	assert.deepEqual(result.contradictions, []);
});

test('malformed items produce indexed errors', () => {
	const result = validateBatch([
		{ id: '', action: 'acquire', duration: 10 },
		{ id: 'r2', action: 'explode' },
		{ id: 'r3', action: 'acquire', duration: 0 },
	]);
	assert.equal(result.valid, false);
	assert.match(result.itemErrors[0], /id is required/);
	assert.match(result.itemErrors[1], /unknown action/);
	assert.match(result.itemErrors[2], /duration/);
});

test('parseBatchText rejects wrong shapes', () => {
	assert.throws(() => parseBatchText('{"items":[]}'));
	assert.throws(() => parseBatchText('not json'));
	const records = parseBatchText('{"records":[{"id":"r1","action":"pause"}]}');
	assert.equal(records.length, 1);
});
