// Client for the Go "reading wake lock panel" data service.
//
// Two correctness guarantees:
//   1. Each fetch owns an AbortController and can be canceled independently;
//      a canceled request never surfaces as a service failure.
//   2. Every panel "view generation" (mount / restore) gets a token.
//      Responses belonging to an older generation are discarded, so a
//      response from a previous version of the UI can never mutate the
//      restored interface.

export class PanelClient {
	constructor({ baseUrl = '/api', fetchImpl, onIgnored } = {}) {
		this.baseUrl = baseUrl;
		this.fetchImpl = fetchImpl || fetch;
		this.onIgnored = typeof onIgnored === 'function' ? onIgnored : () => {};
		this.generation = 0;
		this.abortControllers = new Set();
	}

	// Begin a new UI generation. Aborts every in-flight request from the
	// previous generation and invalidates its late responses.
	beginGeneration() {
		this.generation += 1;
		this.abortAll('superseded by a new panel generation');
		return this.generation;
	}

	abortAll(reason) {
		for (const controller of this.abortControllers) {
			controller.abort(reason);
		}
		this.abortControllers.clear();
	}

	async fetchPanel({ fail = false } = {}) {
		const generation = this.generation;
		const controller = new AbortController();
		this.abortControllers.add(controller);
		const url = `${this.baseUrl}/panel${fail ? '?fail=1' : ''}`;

		try {
			const response = await this.fetchImpl(url, { signal: controller.signal });
			const payload = await response.json().catch(() => ({}));
			if (generation !== this.generation) {
				this.onIgnored({ generation, reason: 'stale generation', payload });
				return { ignored: true };
			}
			if (!response.ok) {
				return {
					ok: false,
					status: response.status,
					error: payload.error || 'panel_error',
					reason: payload.reason || `request failed with status ${response.status}`,
				};
			}
			return { ok: true, status: response.status, data: payload };
		} catch (error) {
			if (error.name === 'AbortError') {
				// Independent cancellation: not a failure of the service.
				return { ok: false, canceled: true, reason: 'panel request canceled' };
			}
			if (generation !== this.generation) {
				this.onIgnored({ generation, reason: 'stale generation', error });
				return { ignored: true };
			}
			return { ok: false, status: 0, error: error.name, reason: error.message };
		} finally {
			this.abortControllers.delete(controller);
		}
	}

	async submitBatch(records) {
		const controller = new AbortController();
		this.abortControllers.add(controller);
		try {
			const response = await this.fetchImpl(`${this.baseUrl}/batch`, {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ records }),
				signal: controller.signal,
			});
			const payload = await response.json().catch(() => ({}));
			return { ok: response.ok, status: response.status, payload };
		} finally {
			this.abortControllers.delete(controller);
		}
	}

	// Cancel just the latest in-flight panel request, independently.
	cancelLatest() {
		const controllers = [...this.abortControllers];
		const latest = controllers[controllers.length - 1];
		if (latest) {
			latest.abort('canceled by user');
			this.abortControllers.delete(latest);
			return true;
		}
		return false;
	}
}
