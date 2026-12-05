// CLDR plural rules mirrored from backend/internal/plural.
// Keep the two implementations in sync; the reconciliation test guards this.

function parseOperands(value) {
  const raw = String(value).trim();
  const unsigned = raw.replace(/^[+-]/, '');
  const [intPart = '0', fracPart] = unsigned.split('.');
  const i = Number.parseInt(intPart || '0', 10);
  const v = fracPart === undefined ? 0 : fracPart.length;
  return { n: Math.abs(Number.parseFloat(unsigned) || 0), i, v };
}

function english(o) {
  return o.v === 0 && o.i === 1 ? 'one' : 'other';
}

function chinese() {
  return 'other';
}

function polish(o) {
  if (o.v !== 0) return 'other';
  if (o.i === 1) return 'one';
  const mod10 = o.i % 10;
  const mod100 = o.i % 100;
  if (mod10 >= 2 && mod10 <= 4 && !(mod100 >= 12 && mod100 <= 14)) {
    return 'few';
  }
  return 'many';
}

const rules = { en: english, zh: chinese, pl: polish };

export function selectPlural(locale, value) {
  const rule = rules[locale];
  if (!rule) return 'other';
  return rule(parseOperands(value));
}

export const supportedLocales = Object.keys(rules);
