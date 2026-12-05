// Pure analysis pipeline: turns measured element data into contrast and
// occlusion findings. Hidden elements are excluded before any computation so
// they can never produce false contrast failures.

import { contrastRatio } from './color.js';
import { analyzeOcclusion } from './geometry.js';
import { effectiveRing } from './policy.js';

export function isVisible(element) {
  return Boolean(
    element &&
      element.visible &&
      element.rect &&
      element.rect.width > 0 &&
      element.rect.height > 0 &&
      element.opacity !== 0 &&
      element.display !== 'none' &&
      element.visibility !== 'hidden'
  );
}

// elements: [{ id, visible, rect, background, interactive, clips: [...rect],
//   occluders: [{id, rect, zIndex}] }]
export function analyzeScene({ elements, policy, scenario, forcedColorsActive }) {
  const ring = effectiveRing(policy, scenario, forcedColorsActive);
  const findings = [];

  for (const element of elements) {
    // Hidden components contribute no findings at all.
    if (!isVisible(element)) continue;

    const background = element.background || '#ffffff';
    const ratio = contrastRatio(ring.color, background);
    const occlusion = analyzeOcclusion(element.rect, ring, element.occluders || [], element.clips || []);

    const problems = [];
    if (ratio < ring.contrastMin) {
      problems.push({
        code: 'low-contrast',
        message: `ring contrast ${ratio.toFixed(2)}:1 is below required ${ring.contrastMin}:1`,
      });
    }
    if (occlusion.ratio < 0.75) {
      problems.push({
        code: 'occluded',
        message: `only ${Math.round(occlusion.ratio * 100)}% of the focus ring is visible`,
      });
    }
    if (occlusion.clipped) {
      problems.push({ code: 'scroll-clipped', message: 'scroll container clips part of the focus ring' });
    }

    findings.push({
      id: element.id,
      label: element.label || element.id,
      interactive: Boolean(element.interactive),
      contrast: Number(ratio.toFixed(2)),
      contrastRequired: ring.contrastMin,
      ringColor: ring.color,
      background,
      forcedColor: ring.forcedColor,
      occlusion,
      status: problems.length === 0 ? 'pass' : 'fail',
      problems,
    });
  }

  const failed = findings.filter((f) => f.status === 'fail').length;
  return {
    scenario,
    forcedColorsActive: Boolean(forcedColorsActive),
    evaluated: findings.length,
    hiddenSkipped: elements.length - findings.length,
    passed: findings.length - failed,
    failed,
    findings,
  };
}
