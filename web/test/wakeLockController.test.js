import test from 'node:test';
import assert from 'node:assert/strict';
import { WakeLockController, WakeLockState, describeWakeLockError } from '../js/wakeLockController.js';

class DOMError extends Error {
	constructor(message) {
		super(message);
		this.name = 'InvalidStateError';
	}
}

function createFakeWakeLock({ rejectWith } = {}) {
	const sentinels = [];
	const wakeLock = {
		activeCount: 0,
		requestCalls: 0,
		async request() {
			this.requestCalls += 1;
			if (rejectWith) {
				const error = new Error(rejectWith.message || 'denied');
				error.name = rejectWith.name;
				throw error;
			}
			const listeners = {};
			const sentinel = {
				released: false,
				addEventListener(type, fn) {
					(listeners[type] ||= []).push(fn);
				},
				dispatch(type) {
					(listeners[type] || []).forEach((fn) => fn());
				},
				release() {
					if (this.released) return Promise.reject(new DOMError('already released'));
					this.released = true;
					sentinels.splice(sentinels.indexOf(sentinel), 1);
					this.dispatch('release');
					return Promise.resolve();
				},
			};
			sentinels.push(sentinel);
			return sentinel;
		},
	};
	return { wakeLock, sentinels };
}

function createController(options = {}) {
	const listeners = {};
	const documentRef = { visibilityState: 'visible', ...options.documentOverrides };
	const controller = new WakeLockController({
		wakeLock: options.wakeLock,
		documentRef,
		addListener: (type, fn) => (listeners[type] = fn),
		removeListener: (type) => delete listeners[type],
		onState: options.onState,
	});
	return { controller, documentRef, listeners };
}
test('successful start retains exactly one active handle', async () => {
	const { wakeLock, sentinels } = createFakeWakeLock();
	const { controller } = createController({ wakeLock });
	await controller.start();
	assert.equal(controller.state, WakeLockState.ACTIVE);
	assert.equal(sentinels.length, 1);
	assert.equal(controller.snapshot().hasHandle, true);
});

test('failed request is reported as failed, never enabled, with a reason', async () => {
	const { wakeLock } = createFakeWakeLock({ rejectWith: { name: 'NotAllowedError' } });
	const states = [];
	const { controller } = createController({ wakeLock, onState: (s) => states.push(s.state) });
	const snapshot = await controller.start();
	assert.equal(snapshot.state, WakeLockState.FAILED);
	assert.equal(snapshot.hasHandle, false);
	assert.match(snapshot.reason, /permission denied/);
	assert.ok(!states.includes(WakeLockState.ACTIVE), 'must never flash as enabled');
});

test('unsupported API fails with explanation', async () => {
	const { controller } = createController({ wakeLock: undefined });
	const snapshot = await controller.start();
	assert.equal(snapshot.state, WakeLockState.FAILED);
	assert.match(snapshot.reason, /not supported/i);
});

test('pause releases immediately and re-entering does not auto-relock', async () => {
	const { wakeLock, sentinels } = createFakeWakeLock();
	const { controller, documentRef, listeners } = createController({ wakeLock });
	await controller.start();
	await controller.pause();
	assert.equal(controller.state, WakeLockState.PAUSED);
	assert.equal(sentinels.length, 0);

	documentRef.visibilityState = 'hidden';
	listeners.visibilitychange();
	documentRef.visibilityState = 'visible';
	listeners.visibilitychange();
	assert.equal(controller.state, WakeLockState.PAUSED);
	assert.equal(wakeLock.requestCalls, 1, 'no automatic re-lock on return');

	await controller.acquire();
	assert.equal(controller.state, WakeLockState.ACTIVE);
	assert.equal(wakeLock.requestCalls, 2);
});

test('tab hidden releases the lock immediately', async () => {
	const { wakeLock, sentinels } = createFakeWakeLock();
	const { controller, documentRef, listeners } = createController({ wakeLock });
	await controller.start();
	documentRef.visibilityState = 'hidden';
	listeners.visibilitychange();
	await new Promise((resolve) => setTimeout(resolve, 0));
	assert.equal(sentinels.length, 0);
	assert.equal(controller.state, WakeLockState.PAUSED);
});

test('repeat requests keep only one valid handle', async () => {
	const { wakeLock, sentinels } = createFakeWakeLock();
	const { controller } = createController({ wakeLock });
	await controller.start();
	await controller.acquire();
	await controller.acquire();
	assert.equal(sentinels.length, 1);
	assert.equal(wakeLock.requestCalls, 3);
});

test('external release (permission loss) transitions immediately to failed', async () => {
	const { wakeLock, sentinels } = createFakeWakeLock();
	const { controller } = createController({ wakeLock });
	await controller.start();
	const handle = sentinels[0];
	handle.released = false;
	handle.dispatch('release');
	assert.equal(controller.state, WakeLockState.FAILED);
	assert.match(controller.reason, /revoked/);
});

test('pagehide releases and detaches listeners', async () => {
	const { wakeLock, sentinels } = createFakeWakeLock();
	const { controller, listeners } = createController({ wakeLock });
	await controller.start();
	listeners.pagehide();
	assert.equal(sentinels.length, 0);
	assert.equal(listeners.visibilitychange, undefined);
});

test('describeWakeLockError maps known error names', () => {
	assert.match(describeWakeLockError({ name: 'SecurityError' }), /secure context/);
	assert.equal(describeWakeLockError(null), 'unknown wake lock failure');
});
