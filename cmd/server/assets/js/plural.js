// Locale plural rules (integer subset of CLDR), mirrored from plural.go.

function langOf(locale) {
  return locale.toLowerCase().split('-')[0];
}

export function requiredPluralCategories(locale) {
  switch (langOf(locale)) {
    case 'zh':
    case 'ja':
    case 'ko':
    case 'th':
    case 'vi':
    case 'id':
    case 'ms':
      return ['other'];
    case 'ar':
      return ['zero', 'one', 'two', 'few', 'many', 'other'];
    case 'ru':
    case 'uk':
    case 'pl':
      return ['one', 'few', 'many', 'other'];
    default:
      return ['one', 'other'];
  }
}

export function pluralCategory(locale, n) {
  const lang = langOf(locale);
  const abs = Math.abs(n);
  const mod = (m) => abs % m;
  switch (lang) {
    case 'zh':
    case 'ja':
    case 'ko':
    case 'th':
    case 'vi':
    case 'id':
    case 'ms':
      return 'other';
    case 'ar':
      if (n === 0) return 'zero';
      if (n === 1) return 'one';
      if (n === 2) return 'two';
      if (mod(100) >= 3 && mod(100) <= 10) return 'few';
      if (mod(100) >= 11 && mod(100) <= 99) return 'many';
      return 'other';
    case 'ru':
    case 'uk':
      if (mod(10) === 1 && mod(100) !== 11) return 'one';
      if (mod(10) >= 2 && mod(10) <= 4 && (mod(100) < 12 || mod(100) > 14)) return 'few';
      if (mod(10) === 0 || (mod(10) >= 5 && mod(10) <= 9) ||
        (mod(100) >= 11 && mod(100) <= 14)) return 'many';
      return 'other';
    case 'pl':
      if (n === 1) return 'one';
      if (mod(10) >= 2 && mod(10) <= 4 && (mod(100) < 12 || mod(100) > 14)) return 'few';
      return 'many';
    default:
      return n === 1 ? 'one' : 'other';
  }
}
