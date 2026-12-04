// Screen Wake Lock controller for long reading sessions.
//
// Invariants enforced here:
//   - at most one active WakeLockSentinel handle is ever retained;
//   - a failed request is reported as "failed" (never as "enabled");
//   - tab hide / page leave / explicit pause release immediately;
//   - re-entering the page after pause never re-locks automatically;
//   - a lock released by the browser (e.g. permission loss) moves the
//     controller to "failed" with an explanatory reason.

export const WakeLockState = Object.freeze({
	IDLE: 'idle',
	REQUESTING: 'requesting',
	ACTIVE: 'active',
	PAUSED: 'paused',
	FAILED: 'failed',
});

const ERROR_REASONS = Object.freeze({
	NotAllowedError:
		'permission denied: the browser or OS refused screen wake lock (check site permissions and battery/permission policy)',
	NotSupportedError:
		'not supported: this browser or device does not expose the Screen Wake Lock API',
	AbortError: 'the wake lock request was canceled before it completed',
	SecurityError:
		'blocked: the page is not in a secure context, so wake lock cannot be used',
});

export function describeWakeLockError(error) {
	if (!error) return 'unknown wake lock failure';
	if (ERROR_REASONS[error.name]) return ERROR_REASONS[error.name];
	return error.message ? `${error.name}: ${error.message}` : error.name;
}

export class WakeLockController {
	constructor({ wakeLock, documentRef, addListener, removeListener, onState } = {}) {
		this.wakeLock = wakeLock;
		this.documentRef = documentRef;
		this.addListener = addListener;
		this.removeListener = removeListener;
		this.onState = typeof onState === 'function' ? onState : () => {};

		this.state = WakeLockState.IDLE;
		this.reason = '';
		this.sentinel = null;
		this.requestSeq = 0;
		this.autoRelock = false;
		this.boundVisibility = () => this.handleVisibility();
		this.boundPageHide = () => this.handlePageHide();
	}

	isSupported() {
		return Boolean(this.wakeLock && typeof this.wakeLock.request === 'function');
	}

	snapshot() {
		return { state: this.state, reason: this.reason, hasHandle: this.sentinel !== null };
	}

	setState(state, reason = '') {
		this.state = state;
		this.reason = reason;
		this.onState(this.snapshot());
	}

	attachLifecycleListeners() {
		if (this.addListener && this.documentRef) {
			this.addListener('visibilitychange', this.boundVisibility);
			this.addListener('pagehide', this.boundPageHide);
		}
	}

	detachLifecycleListeners() {
		if (this.removeListener && this.documentRef) {
			this.removeListener('visibilitychange', this.boundVisibility);
			this.removeListener('pagehide', this.boundPageHide);
		}
	}

	// Start focused reading and request screen-always-on.
	async start() {
		if (!this.isSupported()) {
			this.setState(
				WakeLockState.FAILED,
				'not supported: this browser or device does not expose the Screen Wake Lock API',
			);
			return this.snapshot();
		}
		this.attachLifecycleListeners();
		return this.acquire();
	}

	async acquire() {
		if (!this.isSupported()) {
			this.setState(WakeLockState.FAILED, describeWakeLockError({ name: 'NotSupportedError' }));
			return this.snapshot();
		}
		// Repeat requests: release any existing handle first so that only one
		// valid sentinel is ever retained.
		await this.releaseHandle('replaced by a new request');

		const seq = ++this.requestSeq;
		this.autoRelock = false;
		this.setState(WakeLockState.REQUESTING);
		try {
			const sentinel = await this.wakeLock.request('screen');
			if (seq !== this.requestSeq) {
				// A newer request or a release superseded this one.
				if (sentinel && typeof sentinel.release === 'function') sentinel.release();
				return this.snapshot();
			}
			this.retain(sentinel);
			this.setState(WakeLockState.ACTIVE);
		} catch (error) {
			if (seq !== this.requestSeq) return this.snapshot();
			this.sentinel = null;
			this.setState(WakeLockState.FAILED, describeWakeLockError(error));
		}
		return this.snapshot();
	}

	retain(sentinel) {
		this.sentinel = sentinel;
		if (sentinel && typeof sentinel.addEventListener === 'function') {
			sentinel.addEventListener('release', () => {
				if (this.sentinel !== sentinel) return;
				this.sentinel = null;
				if (this.state === WakeLockState.ACTIVE || this.state === WakeLockState.REQUESTING) {
					// Browser/OS took the lock away (permission loss, power mode...).
					this.setState(
						WakeLockState.FAILED,
						'wake lock was revoked by the browser or operating system (for example, permission was removed)',
					);
				}
			});
		}
	}

	async releaseHandle(reason) {
		const seq = ++this.requestSeq;
		const sentinel = this.sentinel;
		this.sentinel = null;
		if (sentinel && typeof sentinel.release === 'function') {
			try {
				await sentinel.release();
			} catch {
				// Already released by the browser; nothing else to do.
			}
		}
		return { seq, reason };
	}

	// Pause: release immediately; returning later must not re-lock by itself.
	async pause() {
		this.autoRelock = false;
		await this.releaseHandle('user paused reading');
		if (this.state !== WakeLockState.FAILED) {
			this.setState(WakeLockState.PAUSED);
		}
		return this.snapshot();
	}

	async stop() {
		this.autoRelock = false;
		await this.releaseHandle('reading session stopped');
		this.detachLifecycleListeners();
		this.setState(WakeLockState.IDLE);
		return this.snapshot();
	}

	handleVisibility() {
		if (!this.documentRef) return;
		if (this.documentRef.visibilityState === 'hidden') {
			this.autoRelock = false;
			// Release immediately when the tab is hidden; do not auto-relock.
			this.releaseHandle('tab hidden').then(() => {
				if (this.state === WakeLockState.ACTIVE || this.state === WakeLockState.REQUESTING) {
					this.setState(WakeLockState.PAUSED, 'released because the tab was hidden');
				}
			});
		}
	}

	handlePageHide() {
		this.autoRelock = false;
		this.releaseHandle('page hidden or unloaded');
		this.detachLifecycleListeners();
		if (this.state === WakeLockState.ACTIVE || this.state === WakeLockState.REQUESTING) {
			this.setState(WakeLockState.PAUSED, 'released because the page was left');
		}
	}
}
