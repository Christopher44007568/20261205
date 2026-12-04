// Pure date/timezone helpers shared by the UI and the Node test suite.
// All calendar math is done on plain {y, m, d} records so nothing depends
// on the browser's local timezone.

export const MS_PER_DAY = 24 * 60 * 60 * 1000;

export function parseISO(value) {
  if (typeof value !== 'string') return null;
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value.trim());
  if (!match) return null;
  const y = Number(match[1]);
  const m = Number(match[2]);
  const d = Number(match[3]);
  if (m < 1 || m > 12 || d < 1 || d > daysInMonth(y, m)) return null;
  return { y, m, d };
}

export function toISO(y, m, d) {
  const mm = String(m).padStart(2, '0');
  const dd = String(d).padStart(2, '0');
  return `${y}-${mm}-${dd}`;
}

export function daysInMonth(y, m) {
  return new Date(Date.UTC(y, m, 0)).getUTCDate();
}

export function addMonths(y, m, delta) {
  const total = (y * 12 + (m - 1)) + delta;
  return { y: Math.floor(total / 12), m: (total % 12) + 1 };
}

export function addDays(parts, delta) {
  const utc = Date.UTC(parts.y, parts.m - 1, parts.d) + delta * MS_PER_DAY;
  const date = new Date(utc);
  return { y: date.getUTCFullYear(), m: date.getUTCMonth() + 1, d: date.getUTCDate() };
}

// Weekday index 0=Sunday .. 6=Saturday for the first day of a month.
export function firstWeekdayOfMonth(y, m) {
  return new Date(Date.UTC(y, m - 1, 1)).getUTCDay();
}

// 42-cell (6-week) grid honoring the locale's first weekday when available.
export function buildMonthGrid(y, m, firstDayOfWeek = 1) {
  const lead = (firstWeekdayOfMonth(y, m) - firstDayOfWeek + 7) % 7;
  const first = addDays({ y, m, d: 1 }, -lead);
  const cells = [];
  let cursor = first;
  for (let i = 0; i < 42; i += 1) {
    cells.push({
      iso: toISO(cursor.y, cursor.m, cursor.d),
      y: cursor.y,
      m: cursor.m,
      d: cursor.d,
      inMonth: cursor.m === m,
    });
    cursor = addDays(cursor, 1);
  }
  return cells;
}

// Offset in ms between UTC and wall-clock time in `timeZone` at `utcMs`.
// Positive means local time is ahead of UTC.
export function zoneOffsetMs(timeZone, utcMs) {
  const dtf = new Intl.DateTimeFormat('en-US', {
    timeZone,
    hourCycle: 'h23',
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', second: '2-digit',
  });
  const parts = dtf.formatToParts(new Date(utcMs));
  const get = (type) => Number(parts.find((p) => p.type === type).value);
  const asUTC = Date.UTC(
    get('year'), get('month') - 1, get('day'),
    get('hour'), get('minute'), get('second'),
  );
  return asUTC - utcMs;
}

// UTC ms of a wall-clock date in `timeZone` at the given hour. Two
// correction passes keep it stable across DST transitions.
export function wallToUTC(y, m, d, hour, timeZone) {
  let guess = Date.UTC(y, m - 1, d, hour);
  let adjusted = guess - zoneOffsetMs(timeZone, guess);
  adjusted = guess - zoneOffsetMs(timeZone, adjusted);
  return adjusted;
}

// Absolute start boundary: midnight of `isoDate` in `timeZone`.
export function startBoundaryUTC(isoDate, timeZone) {
  const parts = parseISO(isoDate);
  if (!parts) return null;
  return new Date(wallToUTC(parts.y, parts.m, parts.d, 0, timeZone)).toISOString();
}

// Absolute end boundary: midnight of the day after `isoDate`, so the
// filter window is [start, end) and includes the whole end day.
export function endBoundaryUTC(isoDate, timeZone) {
  const parts = parseISO(isoDate);
  if (!parts) return null;
  const next = addDays(parts, 1);
  return new Date(wallToUTC(next.y, next.m, next.d, 0, timeZone)).toISOString();
}

export function isEndBeforeStart(startISO, endISO) {
  return Boolean(startISO && endISO && endISO < startISO);
}

export function formatLongDate(isoDate, locale, timeZone) {
  const parts = parseISO(isoDate);
  if (!parts) return '';
  const utcMs = wallToUTC(parts.y, parts.m, parts.d, 12, timeZone);
  return new Intl.DateTimeFormat(locale, {
    timeZone, dateStyle: 'long',
  }).format(new Date(utcMs));
}

export function monthTitle(y, m, locale) {
  return new Intl.DateTimeFormat(locale, { year: 'numeric', month: 'long' })
    .format(new Date(Date.UTC(y, m - 1, 15)));
}

export function weekdayHeaders(locale, firstDayOfWeek = 1) {
  const base = new Intl.DateTimeFormat(locale, { weekday: 'short' });
  const headers = [];
  for (let i = 0; i < 7; i += 1) {
    // 2026-01-04 is a Sunday; offset from the locale's first weekday.
    const day = addDays({ y: 2026, m: 1, d: 4 }, (i + firstDayOfWeek) % 7);
    headers.push(base.format(new Date(Date.UTC(day.y, day.m - 1, day.d))));
  }
  return headers;
}

export function localeFirstDay(locale) {
  try {
    const info = new Intl.Locale(locale).getWeekInfo?.();
    if (info && Number.isInteger(info.firstDay)) return info.firstDay % 7;
  } catch {
    // Fall through to Monday-first default.
  }
  return 1;
}
