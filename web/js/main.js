import { bindKeyboard } from "./keyboard.js";
import { bindEvents } from "./events.js";
import { refresh, showError } from "./app.js";

bindKeyboard(document.querySelector("#tree-table"));
bindEvents();

refresh().catch((err) => showError(`初始化失败：${err.message}`));
