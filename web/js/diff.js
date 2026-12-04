// Section-aware diffing between two parsed snapshot states.
// Every state section is compared independently so the UI can render one
// row per difference and the restore flow can restore sections one by one.

import { stableStringify, isPlainObject, deepClone } from './util.js';

export const SECTIONS = ['route', 'query', 'filters', 'expanded', 'localData'];

export function diffStates(base, target) {
	const result = {
		route: diffRoute(base.route, target.route),
		query: diffMap(base.query, target.query),
		filters: diffMap(base.filters, target.filters),
		expanded: diffStringSet(base.expanded, target.expanded),
		localData: diffLocalData(base, target),
	};
	result.summary = summarize(result);
	return result;
}

export function diffSnapshots(baseEntry, targetEntry) {
	return {
		base: baseEntry.meta,
		target: targetEntry.meta,
		state: diffStates(baseEntry.state, targetEntry.state),
	};
}

function diffRoute(baseRoute, targetRoute) {
	return { key: 'route', label: '路由', changed: baseRoute !== targetRoute, base: baseRoute, target: targetRoute };
}

function diffMap(baseMap, targetMap) {
	const added = [];
	const removed = [];
	const changes = [];
	const baseKeys = new Set(Object.keys(baseMap));
	const targetKeys = new Set(Object.keys(targetMap));

	for (const key of sortedUnion(baseKeys, targetKeys)) {
		const inBase = baseKeys.has(key);
		const inTarget = targetKeys.has(key);
		if (inTarget && !inBase) {
			added.push({ key, value: deepClone(targetMap[key]) });
		} else if (inBase && !inTarget) {
			removed.push({ key, value: deepClone(baseMap[key]) });
		} else if (stableStringify(baseMap[key]) !== stableStringify(targetMap[key])) {
			changes.push({ key, from: deepClone(baseMap[key]), to: deepClone(targetMap[key]) });
		}
	}
	return {
		added,
		removed,
		changes,
		unchangedCount: [...baseKeys].filter((key) => targetKeys.has(key)
			&& stableStringify(baseMap[key]) === stableStringify(targetMap[key])).length,
		changed: added.length + removed.length + changes.length > 0,
	};
}

function diffStringSet(baseList, targetList) {
	const baseSet = new Set(baseList);
	const targetSet = new Set(targetList);
	const added = [...targetSet].filter((id) => !baseSet.has(id)).sort();
	const removed = [...baseSet].filter((id) => !targetSet.has(id)).sort();
	const unchanged = [...baseSet].filter((id) => targetSet.has(id)).sort();
	return { added, removed, unchangedCount: unchanged.length, changed: added.length + removed.length > 0 };
}

function diffLocalData(base, target) {
	const keyDiff = diffMap(
		isPlainObject(base.localData) ? base.localData : {},
		isPlainObject(target.localData) ? target.localData : {},
	);
	return {
		dataVersion: {
			base: base.dataVersion,
			target: target.dataVersion,
			changed: base.dataVersion !== target.dataVersion,
			targetIsOlder: target.dataVersion < base.dataVersion,
			targetIsNewer: target.dataVersion > base.dataVersion,
		},
		keys: keyDiff,
		changed: keyDiff.changed || base.dataVersion !== target.dataVersion,
	};
}

function summarize(result) {
	const counts = {
		route: result.route.changed ? 1 : 0,
		query: countMapChanges(result.query),
		filters: countMapChanges(result.filters),
		expanded: result.expanded.added.length + result.expanded.removed.length,
		localData: countMapChanges(result.localData.keys)
			+ (result.localData.dataVersion.changed ? 1 : 0),
	};
	return {
		counts,
		hasChanges: Object.values(counts).some((count) => count > 0),
	};
}

function countMapChanges(section) {
	return section.added.length + section.removed.length + section.changes.length;
}

function sortedUnion(setA, setB) {
	return [...new Set([...setA, ...setB])].sort();
}
