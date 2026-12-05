import { api } from "./api.js";

const bundles = {};
let currentLang = "zh-CN";

export function currentUiLang() {
  return currentLang;
}

export async function loadUiLanguage(lang) {
  currentLang = lang || "zh-CN";
  if (!bundles[currentLang]) {
    try {
      const data = await api.i18nBundle(currentLang);
      bundles[currentLang] = data.strings || {};
    } catch {
      bundles[currentLang] = bundles["zh-CN"] || {};
    }
  }
  applyI18n();
}

export function t(key) {
  return bundles[currentLang]?.[key] || bundles["zh-CN"]?.[key] || key;
}

export function applyI18n(root = document) {
  root.querySelectorAll("[data-i18n]").forEach((el) => {
    const key = el.getAttribute("data-i18n");
    const value = t(key);
    if (value && value !== key) el.textContent = value;
  });
  document.documentElement.lang = currentLang;
}
