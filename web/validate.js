/* 高对比度校验：普通、焦点、禁用、选中四种状态分别验证。
 * 所有透明叠加先合成最终颜色再计算对比度。 */
(function (global) {
  "use strict";
  const C = typeof module !== "undefined" ? require("./color.js") : global.HCColor;

  // 组件依赖表：key 为组件 id，deps 为该组件用到的主题色。
  // 用户修改某个颜色后，只需重新检查依赖该颜色的组件。
  const COMPONENTS = [
    { id: "button", label: "按钮", deps: ["foreground", "background", "border", "focusOutline"] },
    { id: "input", label: "输入框", deps: ["foreground", "background", "border", "focusOutline"] },
    { id: "link", label: "链接", deps: ["foreground", "background", "focusOutline"] },
    { id: "card", label: "卡片", deps: ["foreground", "background", "border"] },
    { id: "menu", label: "菜单", deps: ["foreground", "background", "border", "focusOutline"] },
  ];

  const STATES = ["normal", "focus", "disabled", "selected"];

  // 高对比度模式采用更严阈值；禁用态在 WCAG 中豁免，这里仍单独
  // 报告但用较低阈值，便于设计者发现“看不见”的禁用控件。
  const THRESHOLDS = {
    normal: { normal: 4.5, hc: 7.0 },
    focus: { normal: 3.0, hc: 4.5 },
    disabled: { normal: 2.0, hc: 3.0 },
    selected: { normal: 4.5, hc: 7.0 },
  };

  // 状态色推导：禁用 = 前景 45% 透明叠加；选中 = 焦点色 30% 透明叠加作底。
  // 这些都是透明叠加，必须合成最终颜色后再校验。
  function stateColors(theme, state) {
    const fg = C.parseColor(theme.foreground);
    const bg = C.parseColor(theme.background);
    const border = C.parseColor(theme.border);
    const focus = C.parseColor(theme.focusOutline);
    switch (state) {
      case "normal":
        return { text: fg, surface: bg, edge: border };
      case "focus":
        return { text: fg, surface: bg, edge: focus };
      case "disabled": {
        const faded = { ...fg, a: fg.a * 0.45 };
        return { text: C.composite(faded, C.flatten([bg])), surface: bg, edge: border };
      }
      case "selected": {
        const selBg = C.composite({ ...focus, a: focus.a * 0.3 }, C.flatten([bg]));
        return { text: fg, surface: selBg, edge: focus };
      }
      default:
        return null;
    }
  }

  function checkState(theme, state, hcMode) {
    const { text, surface, edge } = stateColors(theme, state);
    const threshold = THRESHOLDS[state][hcMode ? "hc" : "normal"];
    // 焦点态校验轮廓与背景的区分度，其余态校验文字与底色的对比度。
    const ratio =
      state === "focus"
        ? C.contrastRatio(edge, surface)
        : C.contrastRatio(text, surface);
    return {
      state,
      ratio: Math.round(ratio * 100) / 100,
      threshold,
      pass: ratio >= threshold,
      finalText: C.toHex(C.flatten([text], surface)),
      finalSurface: C.toHex(C.flatten([surface])),
    };
  }

  function validateComponent(theme, componentId, hcMode) {
    return STATES.map((s) => checkState(theme, s, hcMode));
  }

  function componentsForColor(colorKey) {
    return COMPONENTS.filter((c) => c.deps.includes(colorKey)).map((c) => c.id);
  }

  const api = { COMPONENTS, STATES, validateComponent, checkState, componentsForColor };
  if (typeof module !== "undefined" && module.exports) {
    module.exports = api;
  } else {
    global.HCValidate = api;
  }
})(typeof window !== "undefined" ? window : globalThis);
