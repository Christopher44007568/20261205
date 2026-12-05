import { buildAnalyzeBody } from './core.js';
import { analyzeFontFallback } from './api.js';
import { renderCardResult, setCardLoading, setCardStatus } from './card-result.js';
import {
  state,
  guard,
  els,
  cardEl,
  setNotice,
  renderSummaryOnly,
  renderLate,
  setPersistencePill,
  confirmPersistence,
} from './app-state.js';

function manifestVersion() {
  return state.bundle?.manifest?.manifestVersion ?? '';
}

function languageDraft(languageId) {
  if (state.drafts.has(languageId)) return state.drafts.get(languageId);
  return state.bundle?.strings?.languages?.find((language) => language.id === languageId)?.text ?? '';
}

function disableCardControls(disabled) {
  els.cards.querySelectorAll('.lang-card select, .lang-card button[data-action]').forEach((control) => {
    control.disabled = disabled;
  });
}

function addLateRecord(envelope, result, note) {
  const proof = envelope.persistence ?? {};
  state.late.unshift({
    runId: envelope.runId,
    languageId: result.languageId,
    languageLabel: result.label,
    riskLevel: result.summary?.riskLevel,
    sha256: proof.sha256 || '',
    clientRequestId: envelope.requestId || envelope.data?.clientRequestId || '',
    receivedAt: new Date().toISOString(),
    note,
  });
  renderLate();
}

export async function runInitialAnalysis() {
  const languageIds = (state.bundle?.strings?.languages ?? []).map((language) => language.id);
  const token = guard.begin('__initial__');
  els.persistencePill.textContent = '首次分析中…';
  els.persistencePill.className = 'pill pill-warn';
  setNotice('Go 数据服务正在按请求版本生成全语言结构化载荷…', 'info', 0);
  disableCardControls(true);
  try {
    const body = buildAnalyzeBody({
      languageIds,
      manifestVersion: manifestVersion(),
      clientRequestId: 'initial-batch',
    });
    const envelope = await analyzeFontFallback(body);
    await confirmPersistence(envelope);
    if (!guard.isCurrent(token)) return;
    for (const result of envelope.data.languages ?? []) {
      state.results.set(result.languageId, result);
      const card = cardEl(result.languageId);
      if (card) renderCardResult(card, result);
    }
    state.latestProof = envelope.persistence;
    renderSummaryOnly();
    setPersistencePill(envelope.persistence, envelope.runId);
    setNotice(`全部 ${languageIds.length} 种语言已完成；运行 ${envelope.runId} 的结构化载荷已原子落盘并回读校验。`, 'ok');
  } catch (error) {
    els.persistencePill.textContent = '首次分析失败';
    els.persistencePill.className = 'pill pill-error';
    setNotice(`首次分析失败：${error.message}。页面仍保留已加载的字体名称与测试字符串上下文，可使用“重新加载并重算全部”。`, 'error', 0);
    for (const language of state.bundle?.strings?.languages ?? []) {
      setCardStatus(cardEl(language.id), `分析失败：${error.message}`, 'error');
    }
  } finally {
    disableCardControls(false);
  }
}

export async function recomputeLanguage(languageId, source = 'manual') {
  const card = cardEl(languageId);
  if (!card) return;
  const token = guard.begin(languageId);
  setCardLoading(card, true);
  setCardStatus(card, `正在按请求版本只重算 ${languageId}（${source}）…`, 'loading');

  const override = state.overrides.get(languageId) || '';
  const body = buildAnalyzeBody({
    languageIds: [languageId],
    assignments: override ? { [languageId]: override } : {},
    textOverrides: { [languageId]: languageDraft(languageId) },
    manifestVersion: manifestVersion(),
    clientRequestId: `${languageId}-${source}-epoch${token.epoch}`,
  });

  try {
    const envelope = await analyzeFontFallback(body);
    const result = envelope.data?.languages?.[0];
    if (!result) throw new Error('响应中缺少受影响语言的结构化结果');
    await confirmPersistence(envelope);

    if (guard.isCurrent(token)) {
      state.results.set(languageId, result);
      renderCardResult(card, result);
      state.latestProof = envelope.persistence;
      renderSummaryOnly();
      setPersistencePill(envelope.persistence, envelope.runId);
      setNotice(`已只重算 ${result.label}：${result.summary?.riskLabel ?? '完成'}；${envelope.runId} 已真实落盘并回读。`, 'ok');
    } else {
      addLateRecord(
        envelope,
        result,
        `迟到结果属于 epoch ${token.epoch}，当前语言世代为 ${guard.currentEpoch(languageId)}；已确认落盘并归档，但不覆盖当前卡片。`,
      );
      setNotice(`迟到结果已通过落盘回读并进入台账，${languageId} 卡片保持最新字体选择与文本。`, 'warn');
    }
  } catch (error) {
    if (guard.isCurrent(token)) {
      setCardStatus(card, `重算失败：${error.message}；原字体名称和输入文本已保留`, 'error');
      setNotice(`语言 ${languageId} 局部重算失败：${error.message}`, 'error', 0);
    }
  } finally {
    if (guard.isCurrent(token)) setCardLoading(card, false);
  }
}

export async function runLateDemo() {
  const languageId = 'ar';
  const card = cardEl(languageId);
  if (!card) {
    setNotice('阿拉伯语卡片尚未渲染，无法演练迟到结果。', 'error');
    return;
  }
  const staleToken = guard.begin(languageId);
  const staleBody = buildAnalyzeBody({
    languageIds: [languageId],
    assignments: { [languageId]: 'dejavu-sans' },
    textOverrides: { [languageId]: languageDraft(languageId) },
    delayMs: 1800,
    manifestVersion: manifestVersion(),
    clientRequestId: `late-demo-epoch${staleToken.epoch}-${Date.now()}`,
  });
  setNotice('迟到演练：旧探针延迟 1.8 秒；同时立即发起当前世代重算。', 'info', 0);

  void (async () => {
    try {
      const envelope = await analyzeFontFallback(staleBody);
      const result = envelope.data?.languages?.[0];
      if (!result) throw new Error('迟到响应缺少语言结果');
      await confirmPersistence(envelope);
      if (!guard.isCurrent(staleToken)) {
        addLateRecord(
          envelope,
          result,
          `演练迟到响应（延迟 1.8s，epoch ${staleToken.epoch}）在当前请求之后返回；只有回读确认落盘后才进入完成台账。`,
        );
      }
    } catch (error) {
      setNotice(`迟到演练探针失败：${error.message}`, 'error', 0);
    }
  })();

  await recomputeLanguage(languageId, 'late-demo-current');
}
