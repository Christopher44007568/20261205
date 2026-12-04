/* 主题状态管理：
 * - 预览态与已提交态分离：退出预览绝不写入持久配置；
 * - 修改颜色只重新检查依赖该颜色的组件（增量校验）；
 * - 导入失败回滚到旧主题；
 * - 草稿标明归属并支持继续处理；
 * - 双视图同步的每一轮执行建立独立身份。 */
(function (global) {
  "use strict";
  const C = typeof module !== "undefined" ? require("./color.js") : global.HCColor;
  const V = typeof module !== "undefined" ? require("./validate.js") : global.HCValidate;

  const COLOR_KEYS = ["foreground", "background", "border", "focusOutline"];

  const DEFAULT_THEME = {
    foreground: "#ffffff",
    background: "#000000",
    border: "#ffff00",
    focusOutline: "#00ffff",
  };

  function isValidTheme(t) {
    return (
      t &&
      typeof t === "object" &&
      COLOR_KEYS.every((k) => typeof t[k] === "string" && C.parseColor(t[k]) !== null)
    );
  }

  function createStore({ api, storage, onChange }) {
    const localKey = "hc-theme-committed";
    let committed = { ...DEFAULT_THEME };
    let working = { ...DEFAULT_THEME };
    let hcMode = false;
    let previewActive = false;
    // results: componentId -> 状态校验数组；只保存最近一次校验结果。
    let results = {};
    // 记录每轮实际重新检查的组件，供 UI 展示“增量”。
    let lastChecked = [];

    const persistLocal = () => storage && storage.setItem(localKey, JSON.stringify(committed));

    function emit() {
      onChange && onChange(snapshot());
    }

    function snapshot() {
      return {
        committed: { ...committed },
        working: { ...working },
        hcMode,
        previewActive,
        results,
        lastChecked: [...lastChecked],
      };
    }

    function validateComponents(ids) {
      for (const id of ids) {
        results[id] = V.validateComponent(working, id, hcMode);
      }
      lastChecked = ids;
    }

    const store = {
      COLOR_KEYS,

      init() {
        if (storage) {
          const raw = storage.getItem(localKey);
          if (raw) {
            try {
              const t = JSON.parse(raw);
              if (isValidTheme(t)) {
                committed = t;
                working = { ...t };
              }
            } catch (_) {
              /* 本地配置损坏时忽略，使用默认主题 */
            }
          }
        }
        validateComponents(V.COMPONENTS.map((c) => c.id));
        emit();
      },

      // 从服务端恢复：已提交主题优先；否则若有标明归属的草稿则继续处理。
      async restore() {
        if (!api) return null;
        try {
          const t = await api.getTheme();
          if (isValidTheme(t)) {
            committed = t;
            working = { ...t };
            persistLocal();
            validateComponents(V.COMPONENTS.map((c) => c.id));
            emit();
            return { resumed: "committed" };
          }
        } catch (_) {
          /* 无已提交主题时继续找草稿 */
        }
        try {
          const d = await api.getDraft();
          if (d && isValidTheme(d.theme)) {
            working = { ...d.theme }; // 草稿只进工作区，不污染已提交主题
            validateComponents(V.COMPONENTS.map((c) => c.id));
            emit();
            return { resumed: "draft", ownerId: d.ownerId, updatedAt: d.updatedAt };
          }
        } catch (_) {
          /* 没有草稿 */
        }
        return null;
      },

      setHcMode(on) {
        hcMode = !!on;
        // 阈值随模式变化，需要全量重校。
        validateComponents(V.COMPONENTS.map((c) => c.id));
        emit();
      },

      // 修改颜色：只重新检查依赖该颜色的组件。
      setColor(key, value) {
        if (!COLOR_KEYS.includes(key) || C.parseColor(value) === null) return false;
        working[key] = value;
        validateComponents(V.componentsForColor(key));
        emit();
        return true;
      },

      enterPreview() {
        previewActive = true;
        emit();
      },

      // 退出预览：丢弃临时颜色，恢复已提交主题，绝不写持久配置。
      exitPreview() {
        previewActive = false;
        working = { ...committed };
        validateComponents(V.COMPONENTS.map((c) => c.id));
        emit();
      },

      // 提交：唯一会写持久配置的路径。
      async commit() {
        if (!isValidTheme(working)) throw new Error("invalid theme");
        committed = { ...working };
        previewActive = false;
        persistLocal();
        if (api) {
          await api.putTheme(committed);
          try {
            await api.deleteDraft();
          } catch (_) {
            /* 草稿可能不存在 */
          }
        }
        emit();
      },

      // 保存草稿：归属由服务端按请求身份标记。
      async saveDraft() {
        if (!api || !isValidTheme(working)) return false;
        await api.putDraft(working);
        return true;
      },

      // 导入：任何一步失败都回滚到旧主题。
      importTheme(jsonText) {
        const before = { ...working };
        try {
          const parsed = JSON.parse(jsonText);
          const candidate = parsed && parsed.theme ? parsed.theme : parsed;
          if (!isValidTheme(candidate)) {
            throw new Error("主题缺少有效的颜色字段");
          }
          working = {
            foreground: candidate.foreground,
            background: candidate.background,
            border: candidate.border,
            focusOutline: candidate.focusOutline,
          };
          validateComponents(V.COMPONENTS.map((c) => c.id));
          emit();
          return { ok: true };
        } catch (err) {
          working = before; // 回滚
          validateComponents(V.COMPONENTS.map((c) => c.id));
          emit();
          return { ok: false, error: err.message };
        }
      },

      exportTheme() {
        return JSON.stringify({ version: 1, theme: working }, null, 2);
      },

      snapshot,
    };
    return store;
  }

  const api = { createStore, isValidTheme, DEFAULT_THEME };
  if (typeof module !== "undefined" && module.exports) {
    module.exports = api;
  } else {
    global.HCState = api;
  }
})(typeof window !== "undefined" ? window : globalThis);
