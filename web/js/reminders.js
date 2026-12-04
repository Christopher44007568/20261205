// Reminder delivery: prefers a Notification when permitted, otherwise shows
// an in-page banner. Reminders keep running in the degraded (no lock) mode.

export class ReminderService {
	constructor({ notificationRef, banner, bannerTimeoutMs = 4000 } = {}) {
		this.notificationRef = notificationRef;
		this.banner = banner;
		this.bannerTimeoutMs = bannerTimeoutMs;
		this.bannerTimer = null;
	}

	async ensurePermission() {
		if (!this.notificationRef || typeof this.notificationRef.requestPermission !== 'function') {
			return 'unsupported';
		}
		if (this.notificationRef.permission === 'granted') return 'granted';
		try {
			return await this.notificationRef.requestPermission();
		} catch {
			return 'denied';
		}
	}

	notify(message) {
		if (
			this.notificationRef &&
			typeof this.notificationRef === 'function' &&
			this.notificationRef.permission === 'granted'
		) {
			try {
				new this.notificationRef('阅读提醒', { body: message });
				return 'notification';
			} catch {
				// fall through to banner
			}
		}
		this.showBanner(message);
		return 'banner';
	}

	showBanner(message, kind = 'info') {
		if (!this.banner) return;
		this.banner.textContent = message;
		this.banner.dataset.kind = kind;
		this.banner.hidden = false;
		clearTimeout(this.bannerTimer);
		this.bannerTimer = setTimeout(() => {
			this.banner.hidden = true;
		}, this.bannerTimeoutMs);
	}
}
