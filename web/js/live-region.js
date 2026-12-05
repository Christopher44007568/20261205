// Thin wrapper around the two ARIA live regions used by screen readers.
// Errors use an assertive region so they cannot be drowned out by polite
// status chatter.

export class LiveRegion {
  constructor(root) {
    this.polite = root.querySelector('[data-live="polite"]');
    this.assertive = root.querySelector('[data-live="assertive"]');
    this.utterances = [];
  }

  speak(text, priority) {
    const region = priority >= 100 ? this.assertive : this.polite;
    // Clear first so identical consecutive text still triggers a change event.
    region.textContent = '';
    // Defer the actual write to a new frame, matching how SR vendors expect
    // live-region mutations to be observed.
    queueMicrotask(() => {
      region.textContent = text;
      this.utterances.push({ text, assertive: priority >= 100 });
    });
  }
}

export function createLiveRegions(root) {
  root.innerHTML = `
    <div data-live="polite" role="status" aria-live="polite" aria-atomic="true"></div>
    <div data-live="assertive" role="alert" aria-live="assertive" aria-atomic="true"></div>
  `;
  return new LiveRegion(root);
}
