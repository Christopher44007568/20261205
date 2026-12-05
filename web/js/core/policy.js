// Policy model: scenario resolution, client-side validation and draft
// semantics. Drafts are preview-only and can never mutate the production theme.

import { isValidHexColor } from './color.js';

export const SCENARIOS = ['keyboard', 'mouse', 'touch', 'highContrast'];

export const LIMITS = {
  width: { min: 1, max: 12 },
  offset: { min: -4, max: 16 },
  opacity: { min: 0, max: 100 },
  contrastMin: { min: 1, max: 21 },
  styles: ['solid', 'dashed', 'dotted', 'double'],
};

export function clonePolicy(policy) {
  return JSON.parse(JSON.stringify(policy));
}

export function resolveRing(policy, scenario) {
  const specific = policy[scenario];
  const fallback = policy.default;
  return { ...fallback, ...specific };
}

// In forced high-contrast mode the OS owns colors; report that explicitly and
// keep geometry editable.
export function effectiveRing(policy, scenario, forcedColorsActive) {
  const ring = resolveRing(policy, scenario);
  if (forcedColorsActive) {
    return { ...ring, color: '#ffffff', forcedColor: true, contrastMin: Math.max(ring.contrastMin, 7) };
  }
  return { ...ring, forcedColor: false };
}

export function validateRing(ring, path) {
  const issues = [];
  if (!isValidHexColor(ring.color)) {
    issues.push({ path: `${path}.color`, code: 'format', message: 'color must be #rgb or #rrggbb hex' });
  }
  for (const key of ['width', 'offset', 'opacity']) {
    const bound = LIMITS[key];
    if (!Number.isInteger(ring[key]) || ring[key] < bound.min || ring[key] > bound.max) {
      issues.push({ path: `${path}.${key}`, code: 'range', message: `${key} must be ${bound.min}..${bound.max}` });
    }
  }
  if (typeof ring.contrastMin !== 'number' || ring.contrastMin < LIMITS.contrastMin.min || ring.contrastMin > LIMITS.contrastMin.max) {
    issues.push({ path: `${path}.contrastMin`, code: 'range', message: 'contrastMin must be 1..21' });
  }
  if (!LIMITS.styles.includes(ring.style)) {
    issues.push({ path: `${path}.style`, code: 'enum', message: 'unknown line style' });
  }
  return issues;
}

export function validatePolicy(policy) {
  const issues = [];
  if (!policy || typeof policy.name !== 'string' || policy.name.trim() === '') {
    issues.push({ path: 'name', code: 'required', message: 'policy name must not be empty' });
  }
  for (const section of ['default', ...SCENARIOS]) {
    if (!policy[section]) {
      issues.push({ path: section, code: 'required', message: 'missing ring section' });
      continue;
    }
    issues.push(...validateRing(policy[section], section));
  }
  return issues;
}

// Parse an import document without touching any applied state. The caller only
// applies the returned candidate when validation succeeds.
export function parseImport(text) {
  let candidate;
  try {
    candidate = JSON.parse(text);
  } catch (err) {
    return { ok: false, issues: [{ path: '$', code: 'parse', message: `invalid JSON: ${err.message}` }] };
  }
  const issues = validatePolicy(candidate);
  if (issues.length > 0) return { ok: false, issues };
  return { ok: true, candidate };
}
