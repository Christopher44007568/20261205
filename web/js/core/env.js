// 环境检测、特性支持检测与模拟覆盖。

const TEST_QUERIES = {
  orientation: '(orientation: landscape)',
  'prefers-contrast': '(prefers-contrast: more)',
  'forced-colors': '(forced-colors: active)',
  'prefers-reduced-motion': '(prefers-reduced-motion: reduce)',
  pointer: '(pointer: fine)',
  'any-pointer': '(any-pointer: fine)',
  hover: '(hover: hover)',
  'any-hover': '(any-hover: hover)',
  width: '(width: 1px)',
  'min-width': '(min-width: 1px)',
  'max-width': '(max-width: 1px)',
};

// 浏览器是否支持某媒体特性；不支持时调用方需要标出回退。
export function detectSupport(featureName) {
  if (typeof window === 'undefined' || !window.matchMedia) return false;
  const query = TEST_QUERIES[featureName];
  if (!query) return false;
  try {
    const mql = window.matchMedia(query);
    // 现代浏览器会回显规范化后的查询文本；不支持的特性在旧引擎中序列化为 "not all"。
    return mql.media !== 'not all' && mql.media !== '';
  } catch {
    return false;
  }
}

export function detectAllSupport() {
  const support = {};
  for (const name of Object.keys(TEST_QUERIES)) {
    support[name] = detectSupport(name);
  }
  return support;
}

// 读取真实环境（用户实际设备/浏览器状态）。
export function readRealEnv() {
  const env = {
    orientation: window.matchMedia('(orientation: landscape)').matches ? 'landscape' : 'portrait',
    widthPx: window.innerWidth,
  };
  const discrete = {
    'prefers-contrast': ['no-preference', 'more', 'less', 'custom'],
    'forced-colors': ['none', 'active'],
    'prefers-reduced-motion': ['no-preference', 'reduce'],
    pointer: ['none', 'coarse', 'fine'],
    'any-pointer': ['none', 'coarse', 'fine'],
    hover: ['none', 'hover'],
    'any-hover': ['none', 'hover'],
  };
  for (const [feature, values] of Object.entries(discrete)) {
    env[feature] = values.find((v) =>
      window.matchMedia(`(${feature}: ${v})`).matches) ?? values[0];
  }
  return env;
}

// 模拟状态：仅包含用户显式模拟的字段，null 表示跟随真实环境。
export function createSimulation() {
  return {
    orientation: null,
    pointer: null,
    'any-pointer': null,
    hover: null,
    widthPx: null,
  };
}

// 合并真实环境与模拟覆盖，得到用于匹配的生效环境。
export function effectiveEnv(realEnv, simulation) {
  const env = { ...realEnv };
  for (const [key, value] of Object.entries(simulation)) {
    if (value !== null && value !== undefined && value !== '') {
      env[key] = value;
    }
  }
  return env;
}
