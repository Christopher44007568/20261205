// negotiate.js — dependency-free ECMAScript mirror of internal/negotiate.
//
// The Go HTTP service is the authoritative negotiation engine. This mirror
// implements the same rules so the browser can (a) cross-check every Go
// response ("浏览器镜像一致" badge) and (b) run the same scenarios under
// Node's test runner (tests/negotiate.mirror.test.js).

export const CATALOG_ORDER = [
  'zh-CN', 'zh-TW', 'zh-HK', 'zh-Hant', 'zh',
  'en-US', 'en-GB', 'en',
  'fr-FR', 'fr-CA', 'fr', 'de-DE', 'de',
  'ja-JP', 'ja', 'ko-KR', 'ko',
  'es-ES', 'es', 'pt-BR', 'pt', 'ru-RU', 'ru',
  'ar-SA', 'ar', 'it-IT', 'it', 'nl-NL', 'nl',
  'pl-PL', 'pl', 'tr-TR', 'tr', 'vi-VN', 'vi',
  'id-ID', 'id', 'th-TH', 'th', 'hi-IN', 'hi', 'sv-SE', 'sv',
];

export const CATALOG_LABELS = {
  'zh-CN': '简体中文（中国大陆）', 'zh-TW': '繁體中文（台灣）',
  'zh-HK': '繁體中文（香港）', 'zh-Hant': '中文（繁体脚本）', 'zh': '中文（通用）',
  'en-US': 'English（美国）', 'en-GB': 'English（英国）', 'en': 'English（通用）',
  'fr-FR': 'Français（法国）', 'fr-CA': 'Français（加拿大）', 'fr': 'Français（通用）',
  'de-DE': 'Deutsch（德国）', 'de': 'Deutsch（通用）',
  'ja-JP': '日本語（日本）', 'ja': '日本語（通用）',
  'ko-KR': '한국어（韩国）', 'ko': '한국어（通用）',
  'es-ES': 'Español（西班牙）', 'es': 'Español（通用）',
  'pt-BR': 'Português（巴西）', 'pt': 'Português（通用）',
  'ru-RU': 'Русский（俄罗斯）', 'ru': 'Русский（通用）',
  'ar-SA': 'العربية（沙特）', 'ar': 'العربية（通用）',
  'it-IT': 'Italiano（意大利）', 'it': 'Italiano（通用）',
  'nl-NL': 'Nederlands（荷兰）', 'nl': 'Nederlands（通用）',
  'pl-PL': 'Polski（波兰）', 'pl': 'Polski（通用）',
  'tr-TR': 'Türkçe（土耳其）', 'tr': 'Türkçe（通用）',
  'vi-VN': 'Tiếng Việt（越南）', 'vi': 'Tiếng Việt（通用）',
  'id-ID': 'Bahasa Indonesia（印尼）', 'id': 'Bahasa Indonesia（通用）',
  'th-TH': 'ไทย（泰国）', 'th': 'ไทย（通用）',
  'hi-IN': 'हिन्दी（印度）', 'hi': 'हिन्दी（通用）',
  'sv-SE': 'Svenska（瑞典）', 'sv': 'Svenska（通用）',
};

export const PRESET_SETS = {
  standard: ['zh-CN', 'en-US', 'en'],
  'zh-en': ['zh-CN', 'zh-TW', 'en-US', 'en-GB', 'en'],
  eastasia: ['zh-CN', 'zh-TW', 'zh-HK', 'zh', 'ja-JP', 'ko-KR'],
  europe: ['en-GB', 'fr-FR', 'fr-CA', 'fr', 'de-DE', 'es-ES', 'it-IT', 'nl-NL'],
  all: [...CATALOG_ORDER],
  minimal: ['en-US'],
};

export const VERSIONS = [
  { id: 'v1', label: 'v1 · 基线加权协商', profile: 'legacy', revision: 'negotiation-baseline-v1', current: false },
  { id: 'v2-region', label: 'v2-region · 地区变体逐级回退', profile: 'region', revision: 'change/region-variant', current: false },
  { id: 'v2-normalize', label: 'v2-normalize · 权重与重复规范化', profile: 'normalize', revision: 'change/weight-normalize', current: false },
  { id: 'v2', label: 'v2 · 合并版（当前默认）', profile: 'combined', revision: 'integration/worktree', current: true },
];

export function label(tag) {
  const canonical = parseTag(tag).string();
  return CATALOG_LABELS[canonical] || canonical;
}

const isLetters = (s) => [...s].every((ch) => /\p{L}/u.test(ch));
const isDigits = (s) => [...s].every((ch) => ch >= '0' && ch <= '9');

export function titleCase(s) {
  if (!s) return s;
  const runes = [...s.toLowerCase()];
  runes[0] = runes[0].toUpperCase();
  return runes.join('');
}

export function parseTag(raw) {
  raw = (raw || '').trim();
  const tag = { raw, language: '', script: '', region: '' };
  tag.string = () => {
    let out = tag.language;
    if (tag.script) out += '-' + tag.script;
    if (tag.region) out += '-' + tag.region;
    return out;
  };
  if (!raw) return tag;
  const parts = raw.split('-');
  tag.language = parts[0].toLowerCase();
  for (const sub of parts.slice(1)) {
    if (sub.length === 4 && isLetters(sub)) tag.script = titleCase(sub);
    else if (sub.length === 2 && isLetters(sub)) tag.region = sub.toUpperCase();
    else if (sub.length === 3 && isDigits(sub)) tag.region = sub.toUpperCase();
  }
  return tag;
}

export function canonicalKey(tag) {
  return parseTag(tag).string();
}

export function splitEntries(text) {
  return String(text || '')
    .split(/[,\r\n]/)
    .map((part) => part.trim())
    .filter((part) => part !== '');
}

const RE_SEMICOLON_Q = /^(.*?)[;]\s*q\s*=\s*(\S+?)\s*$/i;
const RE_KEYWORD_Q = /^(.*?)\s+q\s*[=:]\s*(\S+?)\s*$/i;
const RE_SEP_WEIGHT = /^(.*?)\s*[=:]\s*([0-9]+(?:\.[0-9]+)?)\s*$/;
const RE_TRAIL_WEIGHT = /^(.*?)\s+([0-9]+(?:\.[0-9]+)?)\s*$/;

export function splitTagWeight(entry) {
  entry = entry.trim();
  for (const re of [RE_SEMICOLON_Q, RE_KEYWORD_Q, RE_SEP_WEIGHT, RE_TRAIL_WEIGHT]) {
    const m = entry.match(re);
    if (m) return { tagText: m[1].trim(), weightRaw: m[2].trim(), hasWeight: true };
  }
  return { tagText: entry, weightRaw: '', hasWeight: false };
}

export function simpleChain(tag) {
  const chain = [{ tag: tag.string(), level: 'exact', depth: 0 }];
  if (tag.language && (tag.region || tag.script)) {
    chain.push({ tag: tag.language, level: 'primary', depth: 1 });
  }
  return chain;
}

export function chainLeveled(tag) {
  const chain = [];
  const seen = new Set();
  const add = (candidateTag, level) => {
    if (!candidateTag || seen.has(candidateTag)) return;
    seen.add(candidateTag);
    chain.push({ tag: candidateTag, level, depth: chain.length });
  };
  add(tag.string(), 'exact');
  if (tag.region && tag.script) add(`${tag.language}-${tag.script}`, 'region');
  if (tag.region && !tag.script) add(tag.language, 'region');
  if (tag.script) add(tag.language, 'script');
  add(tag.language, 'primary');
  return chain;
}

export function availableIndex(available) {
  const index = new Map();
  const extra = [];
  for (const raw of available || []) {
    const trimmed = String(raw || '').trim();
    if (!trimmed) continue;
    const canonical = parseTag(trimmed).string();
    if (!index.has(canonical)) index.set(canonical, raw);
    if (!CATALOG_LABELS[canonical]) extra.push(canonical);
  }
  return { index, extra };
}

export function defaultSelection(index, extra) {
  for (const tag of CATALOG_ORDER) {
    if (index.has(tag)) return tag;
  }
  if (extra.length > 0) return extra[0];
  if (index.size > 0) return [...index.keys()][0];
  return '';
}
export function parseLegacy(text) {
  const prefs = [];
  const seen = new Set();
  let order = 0;
  for (const entry of splitEntries(text)) {
    const { tagText, weightRaw, hasWeight } = splitTagWeight(entry);
    const tag = parseTag(tagText);
    const key = tag.string();
    if (key === '' || seen.has(key.toLowerCase())) continue;
    seen.add(key.toLowerCase());
    let weight = 1;
    if (hasWeight) {
      const value = Number.parseFloat(weightRaw);
      if (Number.isFinite(value)) weight = value;
    }
    prefs.push({ raw: entry, tag, weight, order });
    order += 1;
  }
  prefs.sort((a, b) => b.weight - a.weight);
  return prefs;
}

function decimalDigits(s) {
  const dot = s.indexOf('.');
  if (dot < 0) return 0;
  let digits = 0;
  for (const ch of s.slice(dot + 1)) if (ch >= '0' && ch <= '9') digits += 1;
  return digits;
}

export function normalizePreferences(text) {
  const norm = {
    entries: [],
    report: { inputEntries: 0, effectiveEntries: 0, weightFixes: [], duplicates: [], notes: [] },
  };
  const rawEntries = splitEntries(text);
  norm.report.inputEntries = rawEntries.length;
  const position = new Map();
  const dupRecords = new Map();
  const dupOrder = [];

  rawEntries.forEach((raw, idx) => {
    const { tagText, weightRaw, hasWeight } = splitTagWeight(raw);
    const tag = parseTag(tagText);
    const key = tag.string();
    if (key === '') {
      norm.report.notes.push(`第 ${idx + 1} 条偏好无法识别语言标记，已忽略：${raw}`);
      return;
    }
    let q = 1;
    let issue = '';
    if (!hasWeight) {
      issue = 'missing';
    } else {
      const value = Number.parseFloat(weightRaw.trim());
      if (!Number.isFinite(value)) {
        q = 1;
        issue = 'invalid';
        norm.report.weightFixes.push({
          raw, original: weightRaw, q: 1, action: 'defaulted',
          detail: `权重 ${weightRaw} 不是合法数字，安全回退为 q=1.0`,
        });
      } else {
        q = value;
        if (q < 0 || q > 1) {
          q = Math.max(0, Math.min(1, q));
          issue = 'clamped';
          norm.report.weightFixes.push({
            raw, original: weightRaw, q, action: 'clamped',
            detail: `权重 ${weightRaw} 超出 [0,1]，已钳制为 ${q.toFixed(3)}`,
          });
        }
        if (decimalDigits(weightRaw) > 3) {
          q = Math.round(q * 1000) / 1000;
          issue = 'rounded';
          norm.report.weightFixes.push({
            raw, original: weightRaw, q, action: 'rounded',
            detail: `权重小数位超过 3 位，按 q 精度四舍五入为 ${q.toFixed(3)}`,
          });
        }
        if (q === 0) {
          issue = 'zero';
          norm.report.weightFixes.push({
            raw, original: weightRaw, q: 0, action: 'excluded',
            detail: 'q=0 表示该语言不可接受，协商时跳过',
          });
        }
      }
    }

    const entry = {
      raw, tag, weight: q, order: idx, qIssue: issue,
      excluded: q === 0, mergedFrom: [raw],
    };

    if (position.has(key)) {
      const pos = position.get(key);
      const kept = norm.entries[pos];
      let merge = dupRecords.get(key);
      if (!merge) {
        merge = { tag: key, keptQ: kept.weight, count: 1, dropped: [], strategy: 'max_q' };
        dupRecords.set(key, merge);
        dupOrder.push(key);
      }
      merge.count += 1;
      kept.mergedFrom.push(raw);
      if (q > kept.weight) {
        merge.keptQ = q;
        merge.dropped.push(kept.raw);
        kept.weight = q;
        kept.raw = raw;
        kept.qIssue = issue;
        kept.excluded = q === 0;
      } else {
        merge.dropped.push(raw);
      }
      return;
    }

    position.set(key, norm.entries.length);
    norm.entries.push(entry);
  });

  norm.entries.sort((a, b) => b.weight - a.weight);
  for (const key of dupOrder) norm.report.duplicates.push(dupRecords.get(key));
  norm.report.effectiveEntries = norm.entries.length;
  if (norm.report.weightFixes.length === 0 && norm.report.duplicates.length === 0) {
    norm.report.notes.push('偏好列表无需规范化：权重合法且无重复语言');
  }
  return norm;
}

const VERSION_LABELS = Object.fromEntries(VERSIONS.map((v) => [v.id, v.label]));

function applyOverride(result, override, index) {
  const key = (override || '').trim();
  if (!key) return;
  const canonical = parseTag(key).string();
  if (!index.has(canonical)) {
    result.warnings.push(`手动覆盖语言 ${canonical} 不在当前可用集合中，覆盖未生效，保持自动协商结果`);
    return;
  }
  result.source = 'manual_override';
  result.override = canonical;
  result.selected = canonical;
  result.selectedName = label(canonical);
}

function walkPreferences(prefs, index, chain, trace) {
  for (let pi = 0; pi < prefs.length; pi += 1) {
    const pref = prefs[pi];
    if (pref.weight === 0) {
      trace.push({
        prefIndex: pi, raw: pref.raw, canonical: pref.tag.string(), q: pref.weight,
        candidate: pref.tag.string(), level: 'exact', matched: false, selected: false,
        reason: '权重 q=0 表示不可接受，跳过该偏好',
      });
      continue;
    }
    for (const cand of chain(pref.tag)) {
      const step = {
        prefIndex: pi, raw: pref.raw, canonical: pref.tag.string(), q: pref.weight,
        candidate: cand.tag, level: cand.level, matched: false, selected: false, reason: '',
      };
      if (index.has(cand.tag)) {
        step.matched = true;
        step.selected = true;
        step.reason = '候选标记命中本地可用语言';
        trace.push(step);
        return cand.tag;
      }
      step.reason = '本地可用集合中不存在该候选标记';
      trace.push(step);
    }
  }
  return '';
}

// negotiate mirrors negotiate.Engine.Negotiate for the four profiles.
export function negotiate(req) {
  let version = req.version || 'v1';
  const known = VERSIONS.some((v) => v.id === version);
  if (!known) version = 'v1';
  const profile = VERSIONS.find((v) => v.id === version)?.profile || 'legacy';
  const result = {
    version, versionLabel: VERSION_LABELS[version] || version, profile,
    source: 'auto', selected: '', selectedName: '', autoSelected: '',
    trace: [], warnings: [], report: null,
  };
  const { index, extra } = availableIndex(req.available);
  let selected = '';

  if (version === 'v2-region') {
    const prefs = parseLegacy(req.preferencesText);
    selected = walkPreferences(prefs, index, chainLeveled, result.trace);
  } else if (version === 'v2-normalize' || version === 'v2') {
    const norm = normalizePreferences(req.preferencesText);
    result.report = norm.report;
    const chain = version === 'v2' ? chainLeveled : simpleChain;
    selected = walkPreferences(norm.entries, index, chain, result.trace);
  } else {
    const prefs = parseLegacy(req.preferencesText);
    selected = walkPreferences(prefs, index, simpleChain, result.trace);
  }

  if (!selected) {
    selected = defaultSelection(index, extra);
    if (selected) {
      result.trace.push({
        candidate: selected, level: 'default', matched: true, selected: true,
        reason: '所有偏好均未命中，回退到本地默认语言',
      });
    } else {
      result.warnings.push('本地可用语言集合为空，无法协商');
    }
  }
  result.autoSelected = selected;
  result.selected = selected;
  result.selectedName = label(selected);
  applyOverride(result, req.override, index);
  return result;
}
