// Browser-side metric collection: region geometry via getBoundingClientRect
// and readability signals via canvas pixel coverage. The canvas technique
// detects missing glyphs without relying on the experimental FontFaceSet
// check() API.

import { DIAGNOSTIC } from './diagnostics.js';

export class MetricsCollector {
  constructor({ doc = document, sampleFont = '16px serif', sentinel = '\uE000' } = {}) {
    this.doc = doc;
    this.sampleFont = sampleFont;
    this.sentinel = sentinel;
    this.canvas = doc.createElement('canvas');
    this.canvas.width = 64;
    this.canvas.height = 64;
    this.ctx = this.canvas.getContext('2d', { willReadFrequently: true });
  }

  regionBox(element) {
    const rect = element.getBoundingClientRect();
    return {
      x: round3(rect.left),
      y: round3(rect.top),
      width: round3(rect.width),
      height: round3(rect.height),
    };
  }

  glyphWidths(text, fontCss) {
    this.ctx.font = fontCss;
    return [...text].map((char) => round3(this.ctx.measureText(char).width));
  }

  // inkRatio returns the fraction of opaque pixels when drawing text.
  inkRatio(text, fontCss) {
    const ctx = this.ctx;
    ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);
    ctx.font = fontCss;
    ctx.fillStyle = '#000';
    ctx.textBaseline = 'top';
    ctx.fillText(text.slice(0, 6), 2, 2);
    const { data } = ctx.getImageData(0, 0, this.canvas.width, this.canvas.height);
    let opaque = 0;
    for (let i = 3; i < data.length; i += 4) {
      if (data[i] > 0) opaque += 1;
    }
    return round3(opaque / data.length * 4);
  }

  // missingRunes compares each rune against a Private Use Area sentinel: a
  // font lacking the rune renders the same fallback .notdef outline as the
  // sentinel, producing identical pixel coverage.
  missingRunes(text, fontCss) {
    const sentinel = this.#pixelSignature(this.sentinel, fontCss);
    const missing = new Set();
    for (const rune of new Set([...text])) {
      if (rune.trim() === '') continue;
      const signature = this.#pixelSignature(rune, fontCss);
      // Same opaque area as the Private Use Area sentinel means the font
      // substituted its .notdef outline, i.e. this rune has no glyph.
      if (signature.opaque > 0 && signature.opaque === sentinel.opaque
        && signature.hash === sentinel.hash) {
        missing.add(rune);
      }
    }
    return [...missing];
  }

  #pixelSignature(text, fontCss) {
    const ctx = this.ctx;
    ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);
    ctx.font = fontCss;
    ctx.fillStyle = '#000';
    ctx.textBaseline = 'top';
    ctx.fillText(text, 2, 2);
    const { data } = ctx.getImageData(0, 0, this.canvas.width, this.canvas.height);
    let hash = 2166136261;
    let opaque = 0;
    for (let i = 3; i < data.length; i += 4) {
      if (data[i] > 0) {
        opaque += 1;
        hash = Math.imul(hash ^ data[i], 16777619);
      }
    }
    return { opaque, hash: hash >>> 0 };
  }

  snapshot(element, { fontUsed, fontCss, text }) {
    const style = this.doc.defaultView.getComputedStyle(element);
    return {
      fontUsed,
      box: this.regionBox(element),
      lineHeight: round3(parseFloat(style.lineHeight) || element.offsetHeight),
      inkRatio: this.inkRatio(text, fontCss),
      glyphWidths: this.glyphWidths(text, fontCss),
      takenAt: new Date().toISOString(),
    };
  }
}

export function diagnosticFromCoverage(missingCount, sampledCount) {
  if (sampledCount > 0 && missingCount === sampledCount) {
    return DIAGNOSTIC.MISSING_GLYPH;
  }
  return DIAGNOSTIC.OK;
}

function round3(value) {
  return Math.round(value * 1000) / 1000;
}
