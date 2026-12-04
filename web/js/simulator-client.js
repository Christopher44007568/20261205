// Browser client for the Go data simulator.
//
// Every request carries an origin label and the current tab id; transient
// failures are retried locally with a bounded attempt count and backoff. The
// simulator itself appends each attempt to its on-disk ledger, and the
// browser mirrors the attempts in localStorage so they survive reloads.

import { shortId } from './util.js';

const ATTEMPT_LOG_KEY = 'history-snapshot-differ:v1:attempts';

export class SimulatorClient {
	constructor({ baseUrl = '', tabId, storage = globalThis.localStorage, maxAttempts = 3, backoffMs = 400 } = {}) {
		this.baseUrl = baseUrl;
		this.tabId = tabId ?? this.resolveTabId(storage);
		this.storage = storage;
		this.maxAttempts = maxAttempts;
		this.backoffMs = backoffMs;
	}

	resolveTabId(storage) {
		const key = 'history-snapshot-differ:v1:tab';
		let tabId = storage.getItem(key);
		if (!tabId) {
			tabId = shortId('tab');
			storage.setItem(key, tabId);
		}
		return tabId;
	}

	async fetchWithRetry(origin, { failUntil = 2, signal } = {}) {
		const requestId = shortId(origin);
		let attempt = 0;
		let lastError = null;

		while (attempt < this.maxAttempts) {
			attempt += 1;
			const url = new URL('/api/simulate', this.baseUrl || window.location.origin);
			url.searchParams.set('origin', origin);
			url.searchParams.set('tabId', this.tabId);
			url.searchParams.set('attempt', String(attempt));
			url.searchParams.set('failUntil', String(failUntil));

			const logged = {
				requestId,
				origin,
				tabId: this.tabId,
				attempt,
				at: new Date().toISOString(),
			};
			try {
				const response = await fetch(url, { headers: { 'X-Request-Origin': origin, 'X-Tab-Id': this.tabId }, signal });
				const body = await response.json();
				logged.status = response.status;
				logged.result = response.ok ? 'succeeded' : 'failed';
				logged.retryable = body.retryable === true;
				logged.record = body.record ?? null;
				this.appendAttempt(logged);
				if (response.ok) {
					return { ok: true, attempt, body, requestId };
				}
				lastError = new Error(body.error || `HTTP ${response.status}`);
				if (!body.retryable || attempt >= this.maxAttempts) break;
			} catch (err) {
				logged.status = 0;
				logged.result = 'network-error';
				logged.retryable = true;
				logged.error = err.message;
				this.appendAttempt(logged);
				lastError = err;
				if (attempt >= this.maxAttempts) break;
			}
			await this.delay(attempt);
		}

		return { ok: false, attempt, error: lastError?.message ?? 'exhausted retries', requestId };
	}

	async listServerRequests(origin) {
		const url = new URL('/api/requests', this.baseUrl || window.location.origin);
		if (origin) url.searchParams.set('origin', origin);
		const response = await fetch(url);
		if (!response.ok) throw new Error(`HTTP ${response.status}`);
		return response.json();
	}

	localAttempts() {
	try {
			return JSON.parse(this.storage.getItem(ATTEMPT_LOG_KEY) ?? '[]');
		} catch {
			return [];
		}
	}

	clearLocalAttempts() {
		this.storage.removeItem(ATTEMPT_LOG_KEY);
	}

	appendAttempt(entry) {
		const log = this.localAttempts();
		log.push(entry);
		this.storage.setItem(ATTEMPT_LOG_KEY, JSON.stringify(log.slice(-200)));
	}

	delay(attempt) {
		const ms = this.backoffMs * 2 ** (attempt - 1);
		return new Promise((resolve) => setTimeout(resolve, ms));
	}
}
