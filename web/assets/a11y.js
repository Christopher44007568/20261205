/* a11y.js — 可访问通知（aria-live）与焦点恢复管理。
 * 不依赖任何框架，挂在 window.LocalA11y 上供 app / guide-panel 使用，
 * 同时暴露 window.__a11y 便于自动化验收。
 */
(function () {
  'use strict';

  function accessibleName(el) {
    if (!el) return '';
    if (el.getAttribute && el.getAttribute('aria-label')) return el.getAttribute('aria-label');
    if (el.id) {
      const label = document.querySelector('label[for="' + CSS.escape(el.id) + '"]');
      if (label && label.textContent.trim()) return label.textContent.trim();
    }
    const text = (el.innerText || el.textContent || '').trim();
    return text.replace(/\s+/g, ' ').slice(0, 60);
  }

  function cssPath(el) {
    if (!el || el.nodeType !== 1) return '';
    if (el.id) return '#' + CSS.escape(el.id);
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && node !== document.body) {
      let selector = node.tagName.toLowerCase();
      if (node.classList && node.classList.length) {
        selector += '.' + Array.from(node.classList).slice(0, 2).map(function (c) { return CSS.escape(c); }).join('.');
      }
      const parent = node.parentElement;
      if (parent) {
        const siblings = Array.from(parent.children).filter(function (c) { return c.tagName === node.tagName; });
        if (siblings.length > 1) selector += ':nth-of-type(' + (siblings.indexOf(node) + 1) + ')';
      }
      parts.unshift(selector);
      node = parent;
    }
    return parts.join(' > ');
  }

  /* Announcer：把错误摘要等文本送入 aria-live 区域，屏幕阅读器可获知。
   * 先清空再写入，保证连续相同消息也能重新播报。 */
  function Announcer(politeEl, alertEl) {
    this.politeEl = politeEl;
    this.alertEl = alertEl;
    this.lastMessage = '';
  }

  Announcer.prototype.announce = function (message, options) {
    options = options || {};
    const text = String(message || '').trim();
    if (!text) return;
    this.lastMessage = text;
    const el = options.assertive && this.alertEl ? this.alertEl : this.politeEl;
    if (!el) return;
    el.textContent = '';
    // 双 rAF 确保清空与写入不在同一帧被合并。
    requestAnimationFrame(function () {
      requestAnimationFrame(function () { el.textContent = text; });
    });
  };

  Announcer.prototype.errorSummary = function (parts) {
    const p = parts || {};
    const text = [
      p.title ? p.title + '。' : '',
      p.code ? '错误代码 ' + p.code + '。' : '',
      p.reason ? p.reason + '。' : '',
      p.next ? '下一步：' + p.next + '。' : '',
      p.preserved ? '当前关键词与筛选条件已保留。' : ''
    ].filter(Boolean).join('');
    this.announce(text, { assertive: true });
    return text;
  };

  /* FocusKeeper：记录触发一次操作的原始元素，恢复时优先用仍连接的
   * 元素引用，否则用稳定 CSS 选择器重新查找。 */
  function FocusKeeper() {
    this.root = null; // 一次操作链的“原操作位置”
    this.history = [];
  }

  FocusKeeper.prototype.capture = function (el) {
    const target = el || document.activeElement;
    if (!target || target.nodeType !== 1 || target === document.body) return null;
    const record = {
      el: target,
      selector: cssPath(target),
      label: accessibleName(target),
      tag: target.tagName.toLowerCase(),
      at: Date.now()
    };
    this.root = record;
    this.history.push(record);
    if (this.history.length > 20) this.history.shift();
    return record;
  };

  FocusKeeper.prototype.resolve = function (record) {
    if (!record) return null;
    if (record.el && record.el.isConnected) return record.el;
    if (record.selector) {
      try { return document.querySelector(record.selector); } catch (e) { return null; }
    }
    return null;
  };

  FocusKeeper.prototype.restore = function () {
    const el = this.resolve(this.root);
    if (el && typeof el.focus === 'function') {
      try { el.focus({ preventScroll: false }); } catch (e) { el.focus(); }
      return true;
    }
    return false;
  };

  FocusKeeper.prototype.focus = function (el) {
    if (el && typeof el.focus === 'function') {
      try { el.focus({ preventScroll: false }); } catch (e) { el.focus(); }
      return true;
    }
    return false;
  };

  FocusKeeper.prototype.describeRoot = function () {
    return this.root ? { selector: this.root.selector, label: this.root.label, tag: this.root.tag } : null;
  };

  window.LocalA11y = { Announcer: Announcer, FocusKeeper: FocusKeeper, cssPath: cssPath, accessibleName: accessibleName };
})();
