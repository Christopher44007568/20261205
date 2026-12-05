import { boot, handleAction, switchUiLang } from "./actions.js";
import { showToast } from "./render.js";

document.addEventListener("click", async (event) => {
  const button = event.target.closest("[data-action]");
  if (!button) return;
  if (button.disabled) return;
  const action = button.dataset.action;
  try {
    await handleAction(action, button);
  } catch {
    // Errors are surfaced as toasts inside the action layer; keep the page alive.
  }
});

const langSelect = document.getElementById("ui-lang");
if (langSelect) {
  langSelect.addEventListener("change", (event) => {
    switchUiLang(event.target.value).catch((err) => showToast(err.message || "语言切换失败", true));
  });
}

boot().catch((err) => {
  showToast("初始化失败：" + (err?.message || err), true);
  console.error(err);
});
