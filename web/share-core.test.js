import test from "node:test";
import assert from "node:assert/strict";
import {
  composePlainText,
  isWebShareSupported,
  isShareAbortError,
  makeIdempotencyKey,
} from "./share-core.js";

const draft = {
  title: "周末设计读书会",
  summary: "一起讨论产品设计",
  link: "https://example.com/e/1",
};

test("composePlainText 分段输出标题摘要链接", () => {
  assert.equal(
    composePlainText(draft),
    "标题：周末设计读书会\n\n摘要：一起讨论产品设计\n\n链接：https://example.com/e/1",
  );
});

test("链接可选，为空时不输出链接段", () => {
  const text = composePlainText({ title: "t", summary: "s", link: "" });
  assert.equal(text, "标题：t\n\n摘要：s");
  assert.ok(!text.includes("链接"));
});

test("相同草稿生成稳定幂等键，不同草稿键不同", async () => {
  const keyA = await makeIdempotencyKey("card-1", draft);
  const keyB = await makeIdempotencyKey("card-1", { ...draft });
  const keyC = await makeIdempotencyKey("card-1", { ...draft, title: "别的标题" });
  assert.equal(keyA, keyB);
  assert.notEqual(keyA, keyC);
});

test("仅在 share 与 canShare 同时存在时判定支持", () => {
  assert.equal(isWebShareSupported({}), false);
  assert.equal(isWebShareSupported({ share: () => {} }), false);
  assert.equal(
    isWebShareSupported({ share: () => {}, canShare: () => true }),
    true,
  );
});

test("AbortError 识别为用户取消", () => {
  assert.equal(isShareAbortError({ name: "AbortError" }), true);
  assert.equal(isShareAbortError({ code: 20 }), true);
  assert.equal(isShareAbortError({ name: "TypeError" }), false);
  assert.equal(isShareAbortError(null), false);
});
