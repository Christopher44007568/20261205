// Plain reading timer with periodic reminders. This keeps working even when
// the screen wake lock request fails, so the user falls back to timed
// reading with reminders instead of losing the session.

export class ReadingTimer {
	constructor({ intervalMs = 1000, reminderEverySec = 300, onTick, onReminder, now } = {}) {
		this.intervalMs = intervalMs;
		this.reminderEverySec = reminderEverySec;
		this.onTick = typeof onTick === 'function' ? onTick : () => {};
		this.onReminder = typeof onReminder === 'function' ? onReminder : () => {};
		this.now = now || (() => Date.now());

		this.running = false;
		this.elapsedMs = 0;
		this.startedAt = 0;
		this.timerId = null;
		this.lastReminderAt = 0;
	}

	start() {
		if (this.running) return;
		this.running = true;
		this.startedAt = this.now();
		this.lastReminderAt = this.startedAt;
		this.timerId = setInterval(() => this.tick(), this.intervalMs);
		this.tick();
	}

	pause() {
		if (!this.running) return;
		this.tick();
		clearInterval(this.timerId);
		this.timerId = null;
		this.running = false;
	}

	stop() {
		this.pause();
		this.elapsedMs = 0;
		this.lastReminderAt = 0;
	}

	tick() {
		const now = this.now();
		this.elapsedMs += now - this.startedAt;
		this.startedAt = now;
		this.onTick(this.elapsedMs);

		if (
			this.reminderEverySec > 0 &&
			now - this.lastReminderAt >= this.reminderEverySec * 1000
		) {
			this.lastReminderAt = now;
			this.onReminder(this.elapsedMs);
		}
	}

	elapsedSeconds() {
		return Math.floor(this.elapsedMs / 1000);
	}
}

export function formatDuration(totalSeconds) {
	const hours = Math.floor(totalSeconds / 3600);
	const minutes = Math.floor((totalSeconds % 3600) / 60);
	const seconds = totalSeconds % 60;
	const pad = (value) => String(value).padStart(2, '0');
	return `${pad(hours)}:${pad(minutes)}:${pad(seconds)}`;
}
