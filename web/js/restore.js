// Selective restore planning.
//
// A restore never silently overwrites business data created after the
// snapshot. For every selected section we compute a concrete plan first; the
// UI must show that plan (and its warnings) before `applyRestore` runs.

import { deepClone, isPlainObject } from './util.js';
import { SECTIONS } from './diff.js';

export function planRestore(currentState, snapshot, selectedSections) {
	for (const section of selectedSections) {
		if (!SECTIONS.includes(section)) {
			throw new Error(`unknown restore section: ${section}`);
		}
	}

	const plan = {
		selected: [...selectedSections],
		sections: {},
		warnings: [],
		dataVersion: {
			current: currentState.dataVersion,
			snapshot: snapshot.state.dataVersion,
		},
	};

	if (selectedSections.includes('route')) {
		plan.sections.route = {
			from: currentState.route,
			to: snapshot.state.route,
			changed: currentState.route !== snapshot.state.route,
		};
	}
	for (const section of ['query', 'filters']) {
		if (selectedSections.includes(section)) {
			plan.sections[section] = {
				from: deepClone(currentState[section]),
				to: deepClone(snapshot.state[section]),
				changed: JSON.stringify(currentState[section]) !== JSON.stringify(snapshot.state[section]),
			};
		}
	}
	if (selectedSections.includes('expanded')) {
		plan.sections.expanded = {
			from: [...currentState.expanded],
			to: [...snapshot.state.expanded],
			changed: JSON.stringify([...currentState.expanded].sort())
				!== JSON.stringify([...snapshot.state.expanded].sort()),
		};
	}
	if (selectedSections.includes('localData')) {
		const merged = mergeLocalData(currentState.localData, snapshot.state.localData);
		plan.sections.localData = merged;
		if (snapshot.state.dataVersion > currentState.dataVersion) {
			plan.warnings.push({
				level: 'info',
				message: `快照数据版本 (${snapshot.state.dataVersion}) 高于当前 (${currentState.dataVersion})，版本号将随恢复更新。`,
			});
		}
		if (snapshot.state.dataVersion < currentState.dataVersion) {
			plan.warnings.push({
				level: 'warning',
				message: `快照数据版本 (${snapshot.state.dataVersion}) 早于当前 (${currentState.dataVersion})；仅补回缺失的 key，已有业务数据保持不动，版本号不回退。`,
			});
		}
		if (merged.preservedKeys.length > 0) {
			plan.warnings.push({
				level: 'warning',
				message: `以下 key 的当前数据比快照新，已跳过覆盖：${merged.preservedKeys.join(', ')}`,
			});
		}
	}

	plan.hasAnyChange = Object.values(plan.sections).some((section) => section.changed !== false
		|| (section.mergedKeys && section.mergedKeys.length > 0));
	return plan;
}

export function applyRestore(currentState, snapshot, plan) {
	const next = {
		route: currentState.route,
		query: deepClone(currentState.query),
		filters: deepClone(currentState.filters),
		expanded: [...currentState.expanded],
		localData: deepClone(currentState.localData),
		dataVersion: currentState.dataVersion,
	};

	for (const section of plan.selected) {
		switch (section) {
			case 'route':
				next.route = plan.sections.route.to;
				break;
			case 'query':
			case 'filters':
				next[section] = deepClone(plan.sections[section].to);
				break;
			case 'expanded':
				next.expanded = [...plan.sections.expanded.to];
				break;
			case 'localData':
				next.localData = deepClone(plan.sections.localData.result);
				if (snapshot.state.dataVersion > next.dataVersion) {
					next.dataVersion = snapshot.state.dataVersion;
				}
				break;
		}
	}
	return next;
}

// Fill-only merge: snapshot keys that do not exist locally are copied; keys
// already present (i.e. business data produced after the snapshot) are kept.
function mergeLocalData(currentData, snapshotData) {
	const current = isPlainObject(currentData) ? currentData : {};
	const snapshot = isPlainObject(snapshotData) ? snapshotData : {};
	const result = deepClone(current);
	const mergedKeys = [];
	const preservedKeys = [];

	for (const key of Object.keys(snapshot).sort()) {
		if (Object.hasOwn(result, key)) {
			preservedKeys.push(key);
		} else {
			result[key] = deepClone(snapshot[key]);
			mergedKeys.push(key);
		}
	}

	return {
		from: deepClone(current),
		to: deepClone(snapshot),
		result,
		mergedKeys,
		preservedKeys,
		changed: mergedKeys.length > 0,
	};
}
