import { WakeLockController, WakeLockState } from './wakeLockController.js';
import { ReadingTimer, formatDuration } from './readingTimer.js';
import { PanelClient } from './panelClient.js';
import { ReminderService } from './reminders.js';
import { parseBatchText, validateBatch } from './batch.js';

const $ = (id) => document.getElementById(id);

class ReadingApp {
	constructor() {
		this.controller = new WakeLockController({
			wakeLock: navigator.wakeLock,
			documentRef: document,
			addListener: (type, fn) => document.addEventListener(type, fn),
			removeListener: (type, fn) => document.removeEventListener(type, fn),
			onState: (snapshot) => this.renderLockState(snapshot),
		});
		this.reminders = new ReminderService({
			notificationRef: window.Notification,
			banner: $('reminder-banner'),
		});
		this.timer = new ReadingTimer({
			reminderEverySec: 300,
			onTick: (elapsed) => {
				$('reading-elapsed').textContent = formatDuration(Math.floor(elapsed / 1000));
			},
			onReminder: () => {
				this.reminders.notify('已经专注阅读 5 分钟，稍作休息或继续吧。');
				$('reminder-count').textContent = String(Number($('reminder-count').textContent) + 1);
			},
		});
		this.panelClient = new PanelClient({
			onIgnored: (info) => {
				$('ignored-count').textContent = String(Number($('ignored-count').textContent) + 1);
				console.info('stale panel response ignored', info);
			},
		});
		this.bindControls();
		this.mountPanel();
	}

	bindControls() {
		$('btn-start').addEventListener('click', () => this.startReading());
		$('btn-pause').addEventListener('click', () => this.pauseReading());
		$('btn-relock').addEventListener('click', () => this.controller.acquire());
		$('btn-stop').addEventListener('click', () => this.stopReading());
		$('panel-refresh').addEventListener('click', () => this.loadPanel(false));
		$('panel-fail').addEventListener('click', () => this.loadPanel(true));
		$('panel-cancel').addEventListener('click', () => {
			if (this.panelClient.cancelLatest()) {
				$('panel-status').textContent = '面板请求已独立取消（不计为失败）';
			}
		});
		$('panel-restore').addEventListener('click', () => this.mountPanel());
		$('batch-submit').addEventListener('click', () => this.submitBatch());
		window.addEventListener('pagehide', () => {
			this.timer.pause();
			this.panelClient.abortAll('page left');
		});
	}

	async startReading() {
		await this.reminders.ensurePermission();
		this.timer.start();
		await this.controller.start();
		if (this.controller.state === WakeLockState.FAILED) {
			// Degraded mode: timer + reminders stay active, lock is not enabled.
			this.reminders.showBanner('屏幕常亮不可用，已降级为带提醒的计时阅读。', 'warning');
		}
	}

	async pauseReading() {
		this.timer.pause();
		await this.controller.pause();
	}

	stopReading() {
		this.timer.stop();
		this.controller.stop();
		$('reading-elapsed').textContent = formatDuration(0);
		$('reminder-count').textContent = '0';
	}

	renderLockState(snapshot) {
		const labels = {
			[WakeLockState.IDLE]: '未启用',
			[WakeLockState.REQUESTING]: '申请中…',
			[WakeLockState.ACTIVE]: '屏幕常亮已启用',
			[WakeLockState.PAUSED]: '已暂停 / 已释放',
			[WakeLockState.FAILED]: '申请失败',
		};
		$('lock-state').textContent = labels[snapshot.state];
		$('lock-state').dataset.state = snapshot.state;
		$('lock-reason').textContent = snapshot.reason || '—';
		$('lock-handle').textContent = snapshot.hasHandle ? '持有 1 个句柄' : '无句柄';
		$('btn-relock').disabled = snapshot.state === WakeLockState.REQUESTING;
	}

	mountPanel() {
		// Restoring the panel starts a fresh generation; old in-flight
		// responses can no longer touch this interface.
		const generation = this.panelClient.beginGeneration();
		$('panel-generation').textContent = String(generation);
		$('panel-status').textContent = `面板已挂载（第 ${generation} 代）`;
		$('panel-policy').textContent = '—';
		this.loadPanel(false);
	}

	async loadPanel(fail) {
		$('panel-status').textContent = '正在请求 Go 数据服务…';
		const result = await this.panelClient.fetchPanel({ fail });
		if (result.ignored || result.canceled) {
			if (result.canceled) $('panel-status').textContent = '请求已取消';
			return;
		}
		if (!result.ok) {
			$('panel-status').textContent = `面板失败（${result.status}）：${result.reason}`;
			return;
		}
		$('panel-status').textContent = '面板数据加载成功';
		$('panel-policy').textContent = result.data.policy;
	}

	async submitBatch() {
		const output = $('batch-result');
		let records;
		try {
			records = parseBatchText($('batch-input').value);
		} catch (error) {
			output.textContent = `JSON 解析失败：${error.message}`;
			output.dataset.kind = 'error';
			return;
		}
		const validation = validateBatch(records);
		if (!validation.valid) {
			output.textContent = JSON.stringify(
				{ rejected: true, itemErrors: validation.itemErrors, contradictions: validation.contradictions },
				null,
				2,
			);
			output.dataset.kind = 'error';
			return;
		}
		const result = await this.panelClient.submitBatch(records);
		output.dataset.kind = result.ok ? 'ok' : 'error';
		output.textContent = JSON.stringify(result.payload, null, 2);
	}
}

new ReadingApp();
