import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, existsSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { FALLBACK_PACKS } from "../js/fallback-data.js";
import { resolveResource } from "../js/langpack.js";

const HERE = dirname(fileURLToPath(import.meta.url));
const WEB = join(HERE, "..");
const ROOT = join(WEB, "..");
const PACKS = join(ROOT, "testdata", "packs");
const FALLBACK_DIR = join(ROOT, "testdata", "fallback");

const readJson = (p) => JSON.parse(readFileSync(p, "utf8"));

test("manifest module resources resolve to generated pack files", () => {
  for (const short of ["v1", "v2"]) {
    const manifest = readJson(join(PACKS, `manifest.${short}.json`));
    assert.equal(manifest.versionShort, short);
    for (const lang of manifest.languages) {
      for (const mod of manifest.modules) {
        if (mod.diagnostic || !mod.resource) continue;
        const resource = resolveResource(mod.resource, manifest.version, lang.code, mod.id);
        const diskRel = resource.replace(/^langpack\//, "");
        const diskPath = join(PACKS, diskRel);
        assert.ok(existsSync(diskPath), `missing pack file ${resource} for ${short}/${lang.code}/${mod.id}`);
        const pack = readJson(diskPath);
        assert.equal(pack.manifestVersion, manifest.version, `${resource} version pin`);
        assert.equal(pack.resource, resource, `${resource} resource field`);
        assert.ok(Object.keys(pack.strings).length > 0, `${resource} has strings`);
      }
    }
  }
});

test("diagnostic modules are exactly the pending/unknown fixtures", () => {
  const manifest = readJson(join(PACKS, "manifest.v2.json"));
  const diag = manifest.modules.filter((m) => m.diagnostic).map((m) => m.id).sort();
  assert.deepEqual(diag, ["experimental", "legacy"]);
  const legacy = manifest.modules.find((m) => m.id === "legacy");
  assert.deepEqual(legacy.dependsOn, ["archive"]);
  const experimental = manifest.modules.find((m) => m.id === "experimental");
  assert.equal(experimental.resource, "");
});

test("bundled JS fallback matches generated testdata fallback JSON", () => {
  for (const lang of ["zh-CN", "en-US", "ja-JP"]) {
    const file = readJson(join(FALLBACK_DIR, `${lang}.json`));
    assert.deepEqual(FALLBACK_PACKS[lang].modules, file.modules, `${lang} fallback drift`);
    assert.equal(FALLBACK_PACKS[lang].revision, 1);
  }
  assert.equal(FALLBACK_PACKS["zh-CN"].modules.editor.strings["editor.save"], "保存文稿");
});

function allV2ZhKeys() {
  const manifest = readJson(join(PACKS, "manifest.v2.json"));
  const keys = new Set();
  for (const mod of manifest.modules) {
    if (mod.diagnostic || !mod.resource) continue;
    const resource = resolveResource(mod.resource, manifest.version, "zh-CN", mod.id);
    const pack = readJson(join(PACKS, resource.replace(/^langpack\//, "")));
    for (const k of Object.keys(pack.strings)) keys.add(k);
  }
  return keys;
}

test("every i18n key bound in index.html exists in zh-CN v2 packs", () => {
  const htmlPath = join(WEB, "index.html");
  if (!existsSync(htmlPath)) {
    test.skip("index.html not created yet");
    return;
  }
  const html = readFileSync(htmlPath, "utf8");
  const keys = [...html.matchAll(/data-i18n(?:-ph|-title|-aria)?="([^"]+)"/g)].map((m) => m[1]);
  assert.ok(keys.length > 20, "expected a richly bound index.html");
  const available = allV2ZhKeys();
  const missing = [...new Set(keys)].filter((k) => !available.has(k));
  assert.deepEqual(missing, [], `index.html references missing keys: ${missing.join(", ")}`);
});

test("every dotted i18n key literal used by app.js exists in zh-CN v2 packs", () => {
  const appPath = join(WEB, "js", "app.js");
  if (!existsSync(appPath)) {
    test.skip("app.js not created yet");
    return;
  }
  const app = readFileSync(appPath, "utf8");
  const literals = [...app.matchAll(/["'`]([a-z][a-z0-9-]*\.[a-zA-Z][a-zA-Z0-9.]*)["'`]/g)].map((m) => m[1]);
  const available = allV2ZhKeys();
  const missing = [...new Set(literals)].filter((k) => !available.has(k));
  assert.deepEqual(missing, [], `app.js references missing keys: ${missing.join(", ")}`);
});
