import { createInstance } from "./api.js";
import {
  buildFixtureDocument,
  createMeasurementFrame,
  nextPaint,
} from "./render.js";
import { measureDocument, validateEvidence } from "./measure.js";

export class MeasurementError extends Error {
  constructor(message, locale, cause) {
    super(message);
    this.name = "MeasurementError";
    this.locale = locale;
    this.cause = cause;
  }
}

export async function measureLocales({
  sampleId,
  locales,
  viewport,
  runId,
  host = document.body,
  onProgress = () => {},
}) {
  const queue = locales.map((locale) => ({ locale }));
  let completed = 0;

  const tasks = queue.map(async ({ locale }) => {
    try {
      const envelope = await createInstance(sampleId);
      const instance = envelope.instance;
      const localeStrings = instance.strings[locale.id] || {};
      const fixtureDocument = buildFixtureDocument({
        sample: instance.sample,
        localeStrings,
        locale: locale.id,
        fontScale: viewport.fontScale,
        height: viewport.height,
      });
      const frame = createMeasurementFrame({
        width: viewport.width,
        height: viewport.height,
        title: `${instance.sample.name} · ${locale.label}`,
      });

      try {
        const loaded = waitForFrame(frame, fixtureDocument, host);
        await loaded;
        await nextPaint(frame);
        const doc = frame.contentDocument;
        if (!doc) throw new Error("无法访问隔离 iframe 的文档");
        const report = measureDocument(doc, {
          sampleId: instance.sample.id,
          locale: locale.id,
          fontScale: viewport.fontScale,
          width: viewport.width,
          height: viewport.height,
        });
        const evidenceCheck = validateEvidence(report);
        if (!evidenceCheck.valid) {
          throw new Error(`警告缺少测量证据: ${evidenceCheck.missing.join(", ")}`);
        }
        completed += 1;
        onProgress({ completed, total: queue.length, locale: locale.id });
        return {
          locale,
          result: {
            ...report,
            runId,
            serviceInstanceId: instance.instance_id,
            issuedAt: instance.issued_at,
            catalogRevision: instance.catalog_revision,
            sampleId: instance.sample.id,
            sampleRevision: instance.sample.revision,
            sampleHash: instance.sample.content_hash,
            checkedAt: new Date().toISOString(),
            fixtureDocument,
          },
        };
      } finally {
        frame.remove();
      }
    } catch (error) {
      throw new MeasurementError(
        `语言 ${locale.label} 测量失败: ${error.message}`,
        locale.id,
        error,
      );
    }
  });

  const settled = await Promise.allSettled(tasks);
  const successes = [];
  const failures = [];
  for (const item of settled) {
    if (item.status === "fulfilled") {
      successes.push(item.value);
    } else {
      failures.push(item.reason);
    }
  }
  return { successes, failures };
}

function waitForFrame(frame, fixtureDocument, host) {
  return new Promise((resolve, reject) => {
    const timeout = setTimeout(() => {
      cleanup();
      reject(new Error("隔离 iframe 加载超时"));
    }, 6000);
    const onLoad = () => {
      cleanup();
      resolve();
    };
    const onError = () => {
      cleanup();
      reject(new Error("隔离 iframe 加载失败"));
    };
    function cleanup() {
      clearTimeout(timeout);
      frame.removeEventListener("load", onLoad);
      frame.removeEventListener("error", onError);
    }
    frame.addEventListener("load", onLoad, { once: true });
    frame.addEventListener("error", onError, { once: true });
    frame.srcdoc = fixtureDocument;
    host.append(frame);
  });
}

export function reportTotals(results) {
  const totals = {
    truncation: 0,
    actionOverlap: 0,
    unclickable: 0,
    explainedScroll: 0,
    warnings: 0,
  };
  for (const result of results) {
    totals.truncation += result.summary?.truncation || 0;
    totals.actionOverlap += result.summary?.actionOverlap || 0;
    totals.unclickable += result.summary?.unclickable || 0;
    totals.explainedScroll += result.summary?.explainedScroll || 0;
    totals.warnings += result.summary?.warnings || 0;
  }
  return totals;
}
