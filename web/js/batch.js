// Client-side mirror of the Go batch rules. Contradictory input is surfaced
// explicitly instead of being silently merged. The server remains the
// authoritative check.

const VALID_ACTIONS = new Set(['acquire', 'release', 'pause']);

export function validateBatch(items) {
	const itemErrors = {};
	const byId = new Map();

	items.forEach((item, index) => {
		if (!item || !item.id) {
			itemErrors[index] = 'id is required';
			return;
		}
		if (!VALID_ACTIONS.has(item.action)) {
			itemErrors[index] = `unknown action "${item.action}"`;
			return;
		}
		if (item.action === 'acquire' && !(Number(item.duration) > 0)) {
			itemErrors[index] = 'duration must be positive for acquire';
			return;
		}
		if (!byId.has(item.id)) byId.set(item.id, []);
		byId.get(item.id).push(index);
	});

	const contradictions = [];
	for (const [id, indexes] of byId) {
		const actions = [...new Set(indexes.map((i) => items[i].action))].sort();
		if (actions.length > 1) {
			contradictions.push({
				id,
				actions,
				reason: 'same record id carries incompatible actions in one batch',
			});
		}
	}

	return {
		valid: Object.keys(itemErrors).length === 0 && contradictions.length === 0,
		itemErrors,
		contradictions,
	};
}

export function parseBatchText(text) {
	const parsed = JSON.parse(text);
	if (!parsed || !Array.isArray(parsed.records)) {
		throw new Error('expected an object with a "records" array');
	}
	return parsed.records;
}
