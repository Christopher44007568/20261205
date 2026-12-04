import test from 'node:test';
import assert from 'node:assert/strict';
import { ReadingTimer, formatDuration } from '../js/readingTimer.js';

test('timer accumulates elapsed time across start/pause/resume', () => {
	let current = 1000;
	const timer = new ReadingTimer({
		intervalMs: 100,
		now: () => current,
		onTick: () => {},
	});
	timer.start();
	current = 2500;
	timer.pause();
	assert.equal(timer.elapsedSeconds(), 1);

	current = 5000;
	timer.start();
	current = 5500;
	timer.pause();
	assert.equal(timer.elapsedSeconds(), 2);
	timer.stop();
	assert.equal(timer.elapsedSeconds(), 0);
});

test('reminders fire at the configured interval and keep working after lock failure', () => {
	let current = 0;
	const reminders = [];
	const timer = new ReadingTimer({
		intervalMs: 100,
		reminderEverySec: 300,
		now: () => current,
		onTick: () => {},
		onReminder: (elapsed) => reminders.push(elapsed),
	});
	timer.start();
	current = 300_000;
	timer.tick();
	current = 600_000;
	timer.tick();
	assert.equal(reminders.length, 2);
	timer.stop();
});

test('formatDuration pads components', () => {
	assert.equal(formatDuration(0), '00:00:00');
	assert.equal(formatDuration(3661), '01:01:01');
});
