/*
 * Browser zoom audit engine.
 *
 * The pure detection helpers are exported for Node-based unit tests; the DOM
 * runner is attached to the same exports object when a document is available.
 * All measurements are CSS pixels inside the iframe document, where the
 * requested zoom has been applied via document.documentElement.style.zoom.
 */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
  root.ZoomAuditEngine = api;
})(typeof self !== 'undefined' ? self : globalThis, function () {
  'use strict';

  const ENGINE_VERSION = 'engine-2026.12.0-1';
  const MIN_TARGET = 44; // WCAG 2.5.5 / AAA-ish comfortable hit size in CSS px
  const EPSILON = 1;

  const KIND = {
    TEXT_CLIPPED: 'text-clipped',
    FIXED_OVERFLOW: 'fixed-overflow',
    TINY_TARGET: 'tiny-target',
    FOCUS_ESCAPE: 'focus-escape',
  };

  const KIND_LABEL = {
    [KIND.TEXT_CLIPPED]: '文字截断',
    [KIND.FIXED_OVERFLOW]: '固定高度溢出',
    [KIND.TINY_TARGET]: '触控目标过小',
    [KIND.FOCUS_ESCAPE]: '键盘焦点越界',
  };

  function clamp(v, min, max) {
    return Math.min(max, Math.max(min, v));
  }

  function round1(v) {
    return Math.round(v * 10) / 10;
  }

  // buildCssPath produces a selector stable enough to re-locate the element
  // when the user jumps from a finding back into the test page.
  function buildCssPath(el) {
    if (el.id) return '#' + cssEscape(el.id);
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && node.tagName.toLowerCase() !== 'html') {
      let part = node.tagName.toLowerCase();
      if (node.classList && node.classList.length) {
        part += '.' + Array.from(node.classList).map(cssEscape).join('.');
      }
      const parent = node.parentElement;
      if (parent) {
        const sameTag = Array.from(parent.children).filter(
          (c) => c.tagName === node.tagName
        );
        if (sameTag.length > 1) {
          part += ':nth-of-type(' + (sameTag.indexOf(node) + 1) + ')';
        }
      }
      parts.unshift(part);
      node = node.parentElement;
    }
    return parts.join(' > ');
  }

  function cssEscape(value) {
    if (typeof CSS !== 'undefined' && CSS.escape) return CSS.escape(value);
    return String(value).replace(/[^a-zA-Z0-9_-]/g, '\\$&');
  }

  function textHint(el) {
    const text = (el.innerText || el.textContent || '').trim().replace(/\s+/g, ' ');
    return text.length > 60 ? text.slice(0, 57) + '…' : text;
  }

  function elementRef(el) {
    return {
      selector: buildCssPath(el),
      tagName: el.tagName.toLowerCase(),
      id: el.id || '',
      className: typeof el.className === 'string' ? el.className : '',
      textHint: textHint(el),
    };
  }

  function effectiveOverflow(el, axis) {
    const style = el.ownerDocument.defaultView.getComputedStyle(el);
    const value = axis === 'x' ? style.overflowX : style.overflowY;
    return value;
  }

  // isScrollable distinguishes real scroll containers from clipping boxes.
  function isScrollable(el, axis) {
    const overflow = effectiveOverflow(el, axis);
    if (overflow === 'auto' || overflow === 'scroll') {
      return axis === 'x'
        ? el.scrollWidth - el.clientWidth > EPSILON
        : el.scrollHeight - el.clientHeight > EPSILON;
    }
    return false;
  }

  function hasClipping(el) {
    const ox = effectiveOverflow(el, 'x');
    const oy = effectiveOverflow(el, 'y');
    return ox === 'hidden' || ox === 'clip' || oy === 'hidden' || oy === 'clip';
  }

 // nearestScrollable returns the first ancestor (including el) that can
  // actually scroll the given axis, so clipped content without such an
  // ancestor is a genuine layout defect instead of normal scrolling.
  function nearestScrollable(el, axis, viewport) {
    let node = el;
    while (node && node.nodeType === 1) {
      if (isScrollable(node, axis)) return node;
      node = node.parentElement;
    }
    const doc = el.ownerDocument;
    const view = doc.defaultView;
    const width = viewport ? viewport.width : view.innerWidth;
    const height = viewport ? viewport.height : view.innerHeight;
    const docScrollable =
      axis === 'x'
        ? doc.documentElement.scrollWidth > width + EPSILON
        : doc.documentElement.scrollHeight > height + EPSILON;
    return docScrollable ? doc.documentElement : null;
  }

  // detectTextClipped flags intentional single/multi-line truncation
  // (ellipsis / nowrap inside a clipping box) and measured glyph clipping.
  function detectTextClipped(el) {
    const style = el.ownerDocument.defaultView.getComputedStyle(el);
    const rect = el.getBoundingClientRect();
    if (rect.width < 4 || rect.height < 4) return null;

    const nowrap = style.whiteSpace === 'nowrap' || style.whiteSpace === 'pre';
    const ellipsis = style.textOverflow === 'ellipsis' || style.textOverflow === 'clip';
    const horizontalClip = el.scrollWidth > el.clientWidth + EPSILON && hasClipping(el);
    const range = textRange(el);
    const verticalClip = range
      ? range.getBoundingClientRect().bottom > el.getBoundingClientRect().bottom + EPSILON &&
        hasClipping(el)
      : false;

    if ((nowrap && horizontalClip) || (ellipsis && horizontalClip) || verticalClip) {
      return {
        kind: KIND.TEXT_CLIPPED,
        severity: 'high',
        message: verticalClip
          ? '文本在垂直方向被固定边界裁切'
          : '文本被省略号或裁切隐藏，放大后信息不可完整阅读',
        evidence: {
          metric: 'text-clip',
          threshold: 'scrollWidth<=clientWidth 且文本可完整渲染',
          values: {
            scrollWidth: round1(el.scrollWidth),
            clientWidth: round1(el.clientWidth),
            rangeBottom: range ? round1(range.bottom) : 0,
            boxBottom: round1(rect.bottom),
          },
          note: nowrap
            ? 'white-space:' + style.whiteSpace + ' 阻止换行'
            : '裁切容器 overflow:hidden/clip',
        },
      };
    }
    return null;
  }

  function textRange(el) {
    const doc = el.ownerDocument;
    const text = el.firstChild && el.firstChild.nodeType === 3 ? el.firstChild : el;
    const range = doc.createRange();
    try {
      range.selectNodeContents(text);
      return range;
    } catch (_e) {
      return null;
    }
  }

  // detectFixedOverflow reports fixed-size clipping boxes whose hidden
  // content cannot be reached through any scroll container.
  function detectFixedOverflow(el, viewport) {
    const style = el.ownerDocument.defaultView.getComputedStyle(el);
    const fixedHeight = style.height !== 'auto' && style.height !== '' && !style.height.includes('%');
    const vertical = el.scrollHeight > el.clientHeight + EPSILON;
    const horizontal = el.scrollWidth > el.clientWidth + EPSILON;
    if (!hasClipping(el)) return null;

    if (fixedHeight && vertical) {
      const scrollable = nearestScrollable(el, 'y', viewport);
      if (scrollable) return null; // normal scrolling reaches the content
      return {
        kind: KIND.FIXED_OVERFLOW,
        severity: 'high',
        message: '固定高度容器裁切了溢出内容，且没有可滚动容器承载',
        evidence: {
          metric: 'fixed-height-overflow-y',
          threshold: 'scrollHeight<=clientHeight 或提供 overflow:auto',
          values: {
            scrollHeight: round1(el.scrollHeight),
            clientHeight: round1(el.clientHeight),
          },
          note: 'height:' + style.height + '; overflow-y:' + style.overflowY,
        },
      };
    }
    if (horizontal && !isScrollable(el, 'x') && !nearestScrollable(el, 'x', viewport)) {
      return {
        kind: KIND.FIXED_OVERFLOW,
        severity: 'medium',
        message: '固定宽度容器横向裁切内容，页面无法横向滚动到达',
        evidence: {
          metric: 'fixed-overflow-x',
          threshold: 'scrollWidth<=clientWidth 或提供 overflow:auto',
          values: {
            scrollWidth: round1(el.scrollWidth),
            clientWidth: round1(el.clientWidth),
          },
          note: 'overflow-x:' + style.overflowX,
        },
      };
    }
    return null;
  }

  function isInteractive(el) {
    const tag = el.tagName.toLowerCase();
    return (
      ['a', 'button', 'input', 'select', 'textarea', 'summary'].includes(tag) ||
      el.hasAttribute('onclick') ||
      el.getAttribute('role') === 'button' ||
      el.tabIndex >= 0
    );
  }

  function detectTinyTarget(el) {
    if (!isInteractive(el) || el.disabled) return null;
    const rect = el.getBoundingClientRect();
    if (rect.width < 2 || rect.height < 2) return null;
    if (rect.width + EPSILON >= MIN_TARGET && rect.height + EPSILON >= MIN_TARGET) {
      return null;
    }
    return {
      kind: KIND.TINY_TARGET,
      severity: 'medium',
      message: '触控目标小于 ' + MIN_TARGET + '×' + MIN_TARGET + ' CSS 像素',
      evidence: {
        metric: 'hit-target',
        threshold: MIN_TARGET + 'x' + MIN_TARGET + ' css px',
        values: {
          widthCss: round1(rect.width),
          heightCss: round1(rect.height),
          widthAtZoom: round1(rect.width),
          heightAtZoom: round1(rect.height),
        },
        note: '测量发生在应用缩放后的 iframe 内，数值为当前缩放下的 CSS 尺寸',
      },
    };
  }

  // evaluateFocusOrder focuses every keyboard-reachable element and reports
  // those whose focus ring lands outside the current visual viewport.
  function evaluateFocusOrder(doc, viewport) {
    const issues = [];
    const candidates = Array.from(doc.querySelectorAll('a[href], button, input, select, textarea, [tabindex]'))
      .filter((el) => {
        if (el.disabled || el.hidden) return false;
        const style = doc.defaultView.getComputedStyle(el);
        if (style.display === 'none' || style.visibility === 'hidden') return false;
        return true;
      });

    const previous = doc.activeElement;
    for (const el of candidates) {
      let focused = false;
      try {
        el.focus({ preventScroll: true });
        focused = doc.activeElement === el;
      } catch (_e) {
        focused = false;
      }
      if (!focused) continue;
      const rect = el.getBoundingClientRect();
      const outside =
        rect.right < -EPSILON ||
        rect.bottom < -EPSILON ||
        rect.left > viewport.width + EPSILON ||
        rect.top > viewport.height + EPSILON;
      if (outside) {
        issues.push({
          element: elementRef(el),
          kind: KIND.FOCUS_ESCAPE,
          severity: 'high',
          message: '键盘 Tab 可聚焦的元素位于可视视口之外',
          evidence: {
            metric: 'focus-rect-vs-viewport',
            threshold: '0<=rect 且 rect<=viewport',
            values: {
              left: round1(rect.left),
              top: round1(rect.top),
              right: round1(rect.right),
              bottom: round1(rect.bottom),
              viewportWidth: viewport.width,
              viewportHeight: viewport.height,
            },
            note: '使用 focus({preventScroll:true})，排除浏览器自动滚动造成的误报',
          },
        });
      }
    }
       if (previous && typeof previous.blur === 'function') {
      try {
        previous.focus({ preventScroll: true });
      } catch (_e) {
        /* ignore */
      }
    }
    return issues;
  }

  // documentScrollProfile separates normal document scrolling from clipping
  // defects by recording which axis scrolls and whether overflow is reachable.
  function documentScrollProfile(doc, viewport) {
    const view = doc.defaultView;
    const html = doc.documentElement;
    const body = doc.body || html;
    const width = viewport ? viewport.width : view.innerWidth;
    const height = viewport ? viewport.height : view.innerHeight;
    const canScrollY =
      html.scrollHeight > height + EPSILON ||
      body.scrollHeight > height + EPSILON;
    const canScrollX =
      html.scrollWidth > width + EPSILON ||
      body.scrollWidth > width + EPSILON;
    return {
      scrollOk: true,
      scrollNote:
        '页面级滚动：x=' +
        (canScrollX ? '可滚动(正常)' : '无') +
        ', y=' +
        (canScrollY ? '可滚动(正常)' : '无'),
      metrics: {
        scrollWidth: round1(html.scrollWidth),
        clientWidth: round1(width),
        scrollHeight: round1(html.scrollHeight),
        clientHeight: round1(height),
      },
    };
  }

  const api = {
    ENGINE_VERSION,
    KIND,
    KIND_LABEL,
    MIN_TARGET,
    buildCssPath,
    elementRef,
    isScrollable,
    nearestScrollable,
    detectTextClipped,
    detectFixedOverflow,
    detectTinyTarget,
    evaluateFocusOrder,
    documentScrollProfile,
    clamp,
  };

  return api;
});
