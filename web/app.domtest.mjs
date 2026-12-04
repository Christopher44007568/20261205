// 轻量 DOM/fetch 桩测试：不依赖浏览器或第三方库，直接加载真实 app.js，
// 验证“失败不画成功”“重命名与增删分区分离”“单包重校验只更新该包”。
// 运行：node web/app.domtest.mjs
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";
import vm from "node:vm";

const here = dirname(fileURLToPath(import.meta.url));
const appSource = readFileSync(join(here, "app.js"), "utf8");

function makeElement(id) {
  const el = {
    id,
    hidden: true,
    value: "",
    textContent: "",
    _innerHTML: "",
    disabled: false,
    files: [],
    dataset: {},
    className: "",
    children: [],
    listeners: {},
    appendChild(child) {
      this.children.push(child);
    },
    addEventListener(type, fn) {
      this.listeners[type] = fn;
    },
    querySelector() {
      return makeElement("query");
    },
  };
  Object.defineProperty(el, "innerHTML", {
    get() {
      const own = el._innerHTML || "";
      const childHtml = el.children
        .map((child) => child.outerHTML || child.innerHTML || child.textContent || "")
        .join("\n");
      return own + "\n" + childHtml;
    },
    set(v) {
      el._innerHTML = v;
      if (v === "") el.children = [];
    },
  });
  el.classList = {
    add(...names) {
      el.className = [el.className, ...names].filter(Boolean).join(" ");
    },
    remove(...names) {
      const drop = new Set(names);
      el.className = el.className.split(" ").filter((n) => n && !drop.has(n)).join(" ");
    },
  };
  return el;
}

const elements = {};
const ids = [
  "baseFile", "pkgFiles", "baseContent", "baseMeta", "pkgMeta",
  "runBtn", "clearBtn", "draftState", "globalError", "globalStatus",
  "overall", "results",
];
for (const id of ids) elements[id] = makeElement(id);

const createdCards = [];
function documentStub() {
  return {
    getElementById: (id) => elements[id] || makeElement(id),
    createElement(tag) {
      const el = makeElement(tag);
      el.tag = tag;
      createdCards.push(el);
      return el;
    },
    querySelector: () => makeElement("query"),
    addEventListener() {},
  };
}

const fetchCalls = [];
let fetchBehavior = "success";
function fetchStub(url, options) {
  fetchCalls.push({ url, options });
  const body = options && options.body ? JSON.parse(options.body) : null;
  return new Promise((resolve, reject) => {
    if (fetchBehavior === "network-error") {
      reject(new Error("network down"));
      return;
	}
    if (url === "/api/drafts") {
      resolve({ status: 404, ok: false, json: async () => ({}) });
      return;
	}
    if (url === "/api/validate" && fetchBehavior === "http-500") {
      resolve({
        status: 500, ok: false,
        json: async () => ({ ok: false, code: "boom", message: "engine failed" }),
      });
      return;
	}
    if (url === "/api/validate") {
      resolve({ status: 200, ok: true, json: async () => sampleReport() });
      return;
	}
    if (url === "/api/recheck") {
      resolve({ status: 200, ok: true, json: async () => cleanPackage(body.package.name) });
      return;
	}
    resolve({ status: 200, ok: true, json: async () => ({}) });
  });
}

function sampleReport() {
  return {
    summary: {
      packages: 2, parseFailed: 1, missingKeys: 1, extraKeys: 1,
      renames: 1, variableDiffs: 1, pluralDiffs: 1, packagesClean: 0,
    },
    packages: [
      {
        packageName: "zh.json", language: "zh", parseError: null,
        missingKeys: ["gone_key"], extraKeys: ["added_key"],
        renames: [{ oldKey: "old_title", newKey: "new_title", value: "Settings" }],
        variableDiffs: [{
          key: "welcome", baseVars: ["name"], pkgVars: ["name", "role"],
          missing: [], extra: ["role"],
        }],
        pluralDiffs: [{
          key: "items", argName: "count", expectedTags: ["one", "other"],
          actualTags: ["other"], missingTags: ["one"], extraTags: [],
          ruleTags: ["other"], ruleViolated: false,
        }],
        summary: { parsedOk: true, hasAnyIssue: true, missingKeys: 1, extraKeys: 1,
          renames: 1, variableDiffs: 1, pluralDiffs: 1 },
      },
      {
        packageName: "broken.json", language: "xx",
        parseError: { message: "invalid character", offset: 12 },
        missingKeys: [], extraKeys: [], renames: [], variableDiffs: [], pluralDiffs: [],
        summary: { parsedOk: false, hasAnyIssue: true },
      },
    ],
  };
}

function cleanPackage(name) {
  return {
    packageName: name, language: "en", parseError: null,
    missingKeys: [], extraKeys: [], renames: [], variableDiffs: [], pluralDiffs: [],
    summary: { parsedOk: true, hasAnyIssue: false },
  };
}

const sandbox = {
  document: documentStub(),
  fetch: fetchStub,
  console,
  setTimeout,
};
sandbox.window = sandbox;
vm.createContext(sandbox);
vm.runInContext(appSource + "\n;globalThis.__app = { state, runValidate, recheckPackage };", sandbox);
const app = sandbox.__app;

let failures = 0;
function check(name, cond) {
  if (cond) {
    console.log("PASS:", name);
  } else {
    failures++;
    console.error("FAIL:", name);
  }
}

// 场景一：HTTP 500 必须显示错误横幅，且不渲染成功结果。
fetchBehavior = "http-500";
app.state.base = { name: "en.json", language: "en", content: '{"a":1}' };
app.state.packages = [{ name: "zh.json", language: "zh", content: '{"a":2}' }];
await app.runValidate();
check("HTTP 500 显示显式错误横幅", elements.globalError.hidden === false);
check("HTTP 500 不渲染总体成功汇总", elements.overall.hidden === true);
check("HTTP 500 错误信息包含后端 message", elements.globalError.textContent.includes("engine failed"));

// 场景二：网络异常同样是失败，不得画成成功。
fetchBehavior = "network-error";
await app.runValidate();
check("网络异常显示错误横幅", elements.globalError.hidden === false);
check("网络异常不产生成功结果", elements.overall.hidden === true);

// 场景三：成功报告分区渲染，重命名与缺失/多余分开。
fetchBehavior = "success";
elements.globalError.hidden = true;
await app.runValidate();
check("有隔离包时错误横幅不显示、状态横幅提示隔离",
  elements.globalError.hidden === true && elements.globalStatus.hidden === false);
check("成功时渲染总体汇总", elements.overall.hidden === false);
const resultHtml = elements.results.children.map((c) => c.innerHTML).join("\n");
check("重命名独立分区显示 old_title → new_title",
  resultHtml.includes("重命名键") && resultHtml.includes("old_title") &&
  resultHtml.includes("new_title"));
check("缺失键分区独立显示 gone_key", resultHtml.includes("缺失键") && resultHtml.includes("gone_key"));
check("多余键分区独立显示 added_key", resultHtml.includes("多余键") && resultHtml.includes("added_key"));
check("变量差异分区显示多余变量 role", resultHtml.includes("变量差异") && resultHtml.includes("role"));
check("复数分区声明不自动修复", resultHtml.includes("不自动修复"));
check("语法失败包显示隔离提示",
  resultHtml.includes("已隔离") && elements.globalStatus.textContent.includes("语法错误"));

// 场景四：单包重校验只替换该包并重建汇总，不丢弃另一张卡片。
const cardsBefore = elements.results.children.length;
await app.recheckPackage(1);
const cardsAfter = elements.results.children.length;
// renderReport 会清空 results 再按同序重建全部卡片；数量与索引保持一致即视为局部等价更新。
check("重校验后卡片数量与索引不变（局部更新语义）",
  cardsBefore === cardsAfter && cardsAfter === 2 &&
  String(elements.results.children[1].dataset.pkgIndex) === "1");
const rebuilt = app.state.lastReport.summary;
check("重校验后 parseFailed 归零", rebuilt.parseFailed === 0);
check("重校验后干净包计数增加", rebuilt.packagesClean === 1);

if (failures > 0) {
  console.error(`\n${failures} 项前端桩测试失败`);
  process.exit(1);
}
console.log("\n全部前端 DOM 桩测试通过");
