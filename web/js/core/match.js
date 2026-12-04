// 前端媒体查询构建、匹配与冲突分析。

export const FEATURES = {
  orientation: {
    label: '方向', values: ['portrait', 'landscape'], kind: 'enum',
  },
  'prefers-contrast': {
    label: '对比度偏好', values: ['no-preference', 'more', 'less', 'custom'], kind: 'enum',
  },
  'forced-colors': {
    label: '强制配色', values: ['none', 'active'], kind: 'enum',
  },
  'prefers-reduced-motion': {
    label: '减少动效', values: ['no-preference', 'reduce'], kind: 'enum',
  },
  pointer: {
    label: '指针类型', values: ['none', 'coarse', 'fine'], kind: 'enum',
  },
  'any-pointer': {
    label: '任意指针类型', values: ['none', 'coarse', 'fine'], kind: 'enum',
  },
  hover: {
    label: '悬停能力', values: ['none', 'hover'], kind: 'enum',
  },
  'any-hover': {
    label: '任意悬停能力', values: ['none', 'hover'], kind: 'enum',
  },
  width: { label: '宽度', kind: 'length' },
  'min-width': { label: '最小宽度', kind: 'length' },
  'max-width': { label: '最大宽度', kind: 'length' },
};

// 构建器条件：{ id, feature, op, value, enabled }
export function createCondition(feature, op, value) {
  return {
    id: `${feature}-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    feature, op: op || ':', value: String(value ?? ''), enabled: true,
  };
}

export function conditionText(condition) {
  const { feature, op, value } = condition;
  return op === ':' ? `${feature}: ${value}` : `${feature} ${op} ${value}`;
}

// 组合条件去重：同 feature+op+value 只保留一个，避免生成两个视觉状态。
export function dedupeConditions(conditions) {
  const seen = new Set();
  const out = [];
  for (const c of conditions) {
    const key = `${c.feature}|${c.op}|${c.value}`;
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(c);
  }
  return out;
}

export function buildQueryText(conditions, mediaType = 'all') {
  const active = dedupeConditions(conditions.filter((c) => c.enabled && c.value !== ''));
  const body = active.map((c) => `(${conditionText(c)})`).join(' and ');
  if (!body) return '';
  return mediaType && mediaType !== 'all' ? `${mediaType} and ${body}` : body;
}

function parseLength(raw) {
  const m = /^(-?\d+(?:\.\d+)?)(px|em|rem|%)?$/.exec(raw.trim());
  if (!m) return null;
  let n = Number(m[1]);
  if (m[2] === 'em' || m[2] === 'rem') n *= 16;
  return { px: n, unit: m[2] || 'px' };
}

// 单条件匹配；unsupported 特性无法判定，由上层走回退。
export function matchCondition(condition, env, support) {
  const { feature, op, value } = condition;
  if (support[feature] === false) {
    return { matched: false, unsupported: true };
  }
  if (FEATURES[feature]?.kind === 'length') {
    const len = parseLength(value);
    const current = env.widthPx;
    if (!len) return { matched: false, badSyntax: true };
    const target = len.unit === '%' ? (len.px / 100) * window.innerWidth : len.px;
    // CSS 边界特性的冒号写法 (min-width: 600px) 等价于 >= 600px。
    let effectiveOp = op;
    if (op === ':') {
      if (feature === 'min-width') effectiveOp = '>=';
      else if (feature === 'max-width') effectiveOp = '<=';
    }
    const cmp = {
      ':': current === target,
      '=': current === target,
      '>': current > target,
      '>=': current >= target,
      '<': current < target,
      '<=': current <= target,
    };
    return { matched: !!cmp[effectiveOp] };
  }
  if (op !== ':') return { matched: false, badSyntax: true };
  return { matched: env[feature] === value };
}

// 查询级冲突：同枚举特性取不同值，或 min-width > max-width。
export function findConflicts(conditions) {
  const active = conditions.filter((c) => c.enabled && c.value !== '');
  const conflicts = [];
  const lastByFeature = new Map();
  let minW = null;
  let maxW = null;
  for (const c of active) {
    const prev = lastByFeature.get(c.feature);
    if (prev && prev.value !== c.value && FEATURES[c.feature]?.kind === 'enum') {
      conflicts.push({
        a: prev, b: c,
        reason: `${c.feature} 不能同时为 ${prev.value} 与 ${c.value}`,
      });
    }
    lastByFeature.set(c.feature, c);
    if (c.feature === 'min-width' || (c.feature === 'width' && c.op !== '<=')) {
      minW = c;
    }
    if (c.feature === 'max-width') maxW = c;
  }
  if (minW && maxW) {
    const a = parseLength(minW.value);
    const b = parseLength(maxW.value);
    if (a && b && a.px > b.px) {
      conflicts.push({
        a: minW, b: maxW,
        reason: `min-width ${minW.value} 大于 max-width ${maxW.value}，没有宽度能同时满足`,
      });
    }
  }
  return conflicts;
}

// 解析样例里的变体查询（仅支持 AND 组合，逗号分隔 OR）。
export function parseVariantQuery(text) {
  if (!text || !text.trim()) return { or: [[]] };
  const or = text.split(',').map((part) => {
    const feats = [];
    const re = /\(\s*([A-Za-z-]+)\s*(?::|(<=|>=|<|>|=))\s*([^)]+?)\s*\)/g;
    let m;
    while ((m = re.exec(part))) {
      feats.push({ feature: m[1], op: m[2] || ':', value: m[3].trim(), id: `${m[1]}@${m[3]}` });
    }
    return feats;
  });
  return { or };
}

// 评估一个变体查询在当前生效环境下的命中情况。
export function evaluateQuery(queryText, env, support) {
  const { or } = parseVariantQuery(queryText);
  const orResults = or.map((conditions) => {
    const hits = [];
    const misses = [];
    const unsupported = [];
    for (const c of conditions) {
      const r = matchCondition(c, env, support);
      if (r.unsupported) unsupported.push(c);
      else if (r.matched) hits.push(c);
      else misses.push(c);
    }
    return { conditions, hits, misses, unsupported };
  });
  const fullHit = orResults.some((r) => r.misses.length === 0 && r.unsupported.length === 0);
  const fallback = !fullHit && orResults.some((r) => r.unsupported.length > 0 && r.misses.length === 0);
  return { fullHit, fallback, orResults };
}
