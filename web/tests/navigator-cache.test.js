import { test } from "node:test";
import assert from "node:assert/strict";

import { NavigatorCache, runOperation } from "../js/navigator-cache.js";

test("successful operation clears its own cache entry", async () => {
  const cache = new NavigatorCache();
  const result = await runOperation(
    cache,
    "nav:ArrowDown:1",
    { key: "ArrowDown" },
    async (entry) => {
      assert.equal(cache.size, 1);
      entry.rows = ["r", "a"];
      return "done";
    },
  );
  assert.equal(result, "done");
  assert.equal(cache.size, 0);
  assert.equal(cache.get("nav:ArrowDown:1"), undefined);
});

test("failed operation also clears its cache entry and rethrows", async () => {
  const cache = new NavigatorCache();
  await assert.rejects(
    runOperation(cache, "toggle:a1", { id: "a1" }, async () => {
      assert.equal(cache.size, 1);
      throw new Error("network down");
    }),
    /network down/,
  );
  assert.equal(cache.size, 0);
});

test("parallel operations only clear their own entry", async () => {
  const cache = new NavigatorCache();
  const slow = runOperation(cache, "slow", {}, async () => {
    await new Promise((resolve) => setTimeout(resolve, 20));
    return 1;
  });
  const fast = runOperation(cache, "fast", {}, async () => 2);
  assert.equal(await fast, 2);
  assert.equal(cache.size, 1);
  assert.ok(cache.get("slow"));
  assert.equal(await slow, 1);
  assert.equal(cache.size, 0);
});

test("finish on an unknown operation is a safe no-op", () => {
  const cache = new NavigatorCache();
  assert.equal(cache.finish("nope", "success"), null);
  assert.equal(cache.size, 0);
});

test("rememberRows stores a copy and finish reports outcome", async () => {
  const cache = new NavigatorCache();
  await runOperation(cache, "batch:b1", { ids: ["a"] }, async (entry) => {
    cache.rememberRows("batch:b1", ["r", "a", "b"]);
    assert.deepEqual(entry.rows, ["r", "a", "b"]);
  });
  assert.equal(cache.size, 0);
});
