import { riskMeta } from './core.js';
import { renderCandidates } from './candidate-view.js';
import { renderEvidence } from './evidence-view.js';
import { renderLayout } from './layout-view.js';
import { measureLayoutSamples } from './browser-layout.js';

export function setCardStatus(card, message, tone = 'muted') {
  const status = card?.querySelector('[data-card-status]');
  if (status) {
    status.textContent = message;
    status.dataset.tone = tone;
  }
}

export function setCardLoading(card, loading) {
  card?.classList.toggle('card-loading', Boolean(loading));
  const select = card?.querySelector('[data-font-select]');
  const recheck = card?.querySelector('[data-action="recheck-language"]');
  if (select) select.disabled = Boolean(loading);
  if (recheck) recheck.disabled = Boolean(loading);
  const reset = card?.querySelector('[data-action="reset-language"]');
  if (reset) reset.disabled = Boolean(loading);
}

export function renderCardResult(card, result) {
  if (!card || !result) return;
  const candidateRegion = card.querySelector('[data-region="candidates"]');
  const evidenceRegion = card.querySelector('[data-region="evidence"]');
  const layoutRegion = card.querySelector('[data-region="layout"]');
  if (candidateRegion) candidateRegion.innerHTML = renderCandidates(result);
  if (evidenceRegion) evidenceRegion.innerHTML = renderEvidence(result);
  if (layoutRegion) layoutRegion.innerHTML = renderLayout(result);
  const meta = riskMeta(result.summary?.riskLevel);
  setCardStatus(
    card,
    `${meta.label} · ${result.selectionVersion ?? result.analyzedAt ?? '已更新'}`,
    result.summary?.riskLevel ?? 'muted',
  );
  void measureLayoutSamples(card);
}
