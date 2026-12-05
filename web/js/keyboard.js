import { api, state, withCache, refresh, showError } from "./app.js";

const NAV_KEYS = new Set([
  "ArrowDown", "ArrowUp", "ArrowLeft", "ArrowRight", "Home", "End",
]);
const TOGGLE_KEYS = new Set([" ", "Enter"]);

// Roving tabindex: only the focused row is in the tab sequence. Horizontal
// and vertical navigation call the Go service and never toggle selection.
export function bindKeyboard(tableEl) {
  tableEl.addEventListener("keydown", async (event) => {
    if (TOGGLE_KEYS.has(event.key)) {
      // Space/Enter toggles the focused row. Checkboxes handle their own
      // space key, so only act when the row itself has focus.
      if (event.target.tagName === "INPUT") {
        return;
      }
      event.preventDefault();
      const id = state.focus;
      if (!id) {
        return;
      }
      try {
        await withCache(`toggle:${id}`, { id }, () => api.toggle(id));
        await refresh();
      } catch {
        showError("选择失败，缓存已清理");
      }
      return;
    }
    if (!NAV_KEYS.has(event.key)) {
      return;
    }
    event.preventDefault();
    const opId = `nav:${event.key}:${Date.now()}`;
    try {
      await withCache(opId, { key: event.key }, async () => {
        await api.navigate(event.key);
      });
      await refresh();
    } catch {
      // Error banner is rendered by withCache; focus stays where it was.
    }
  });

  tableEl.addEventListener("click", async (event) => {
    const twisty = event.target.closest(".twisty");
    if (twisty && !twisty.disabled) {
      const id = twisty.closest("tr").dataset.id;
      try {
        await withCache(`expand:${id}`, { id }, () => api.expand(id));
        await refresh();
      } catch {
        showError("展开操作失败，缓存已清理");
      }
    }
  });
}

export { NAV_KEYS };
