// 指针手势冲突协调台：协调步骤经同源 Go 代理访问本机故障上游。
// 关键不变量：会话因步骤失败而关闭后，任何迟到/过期回包都经 SessionGate 丢弃。

import { SessionGate, formatProxyMeta, GESTURE_CONFIG } from './kernel.js';

const FALLBACK_PLAN = [
  { id: 'capture-begin', title: '记录指针与候选区域链', detail: 'pointerdown 只记录起点' },
  { id: 'threshold', title: '达到移动阈值才判定', detail: '位移超过 8px 才计算主导轴' },
  { id: 'direction', title: '按方向与层级协商', detail: '最内层优先选择可接管区域' },
  { id: 'capture-claim', title: '协商 Pointer Capture', detail: '胜者捕获指针' },
  { id: 'cleanup', title: '结束清理与状态恢复', detail: '释放捕获并恢复快照' },
];

async function getJSON(url, signal) {
  const response = await fetch(url, { headers: { Accept: 'application/json' }, signal });
  let body = null;
  try { body = await response.json(); } catch { body = null; }
  return { httpStatus: response.status, ok: response.ok, body };
}

export function createCoordinationLab(hooks = {}) {
  const gate = new SessionGate();
  const els = {
    state: document.querySelector('[data-session-state]'),
    pill: document.querySelector('[data-session-pill]'),
    run: document.querySelector('[data-session-run]'),
    start: document.getElementById('lab-start'),
    close: document.getElementById('lab-close'),
    reset: document.getElementById('lab-reset'),
    flaky: document.querySelector('[data-fault-flaky]'),
    force: document.querySelector('[data-fault-force]'),
    delay: document.querySelector('[data-fault-delay]'),
    late: document.getElementById('lab-late'),
    steps: document.querySelector('[data-plan-steps]'),
    stats: document.querySelector('[data-proxy-stats]'),
    log: document.querySelector('[data-coord-log]'),
  };

  let running = false;
  let abortController = null;
  let plan = FALLBACK_PLAN.slice();
  let lateTimer = null;

  function nowLabel() {
    const d = new Date();
    const p = (n) => String(n).padStart(2, '0');
    return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
  }

  function log(kind, message) {
    const li = document.createElement('li');
    const time = document.createElement('span');
    time.className = 'log-time';
    time.textContent = nowLabel();
    const text = document.createElement('span');
    text.className = `log-${kind}`;
    text.textContent = message;
    li.append(time, text);
    els.log.appendChild(li);
    while (els.log.children.length > GESTURE_CONFIG.coordLogLimit) {
      els.log.removeChild(els.log.firstChild);
    }
    els.log.scrollTop = els.log.scrollHeight;
    hooks.announce?.(message);
  }

  function setSessionUI(state, text) {
    els.state.dataset.state = state;
    els.state.textContent = `会话：${text}`;
    const pillTone = state === 'running' || state === 'completed' ? 'open'
      : state === 'closed' ? 'closed' : '';
    els.pill.className = `badge badge-session${pillTone ? ` ${pillTone}` : ''}`;
    els.pill.textContent = state === 'closed' ? '协调器已关闭'
      : state === 'running' ? '协调进行中'
      : state === 'completed' ? '协调完成'
      : '协调台未开启';
    const snap = gate.snapshot();
    els.run.textContent = `run=${snap.runId} · 接收 ${snap.accepted} · 忽略 ${snap.ignored} · ${snap.reason}`;
  }

  function renderPlan(steps) {
    els.steps.innerHTML = '';
    steps.forEach((step, index) => {
      const li = document.createElement('li');
      li.className = 'plan-step';
      li.dataset.stepId = step.id;
      li.dataset.status = 'pending';
      li.dataset.index = String(index + 1);
      li.innerHTML = `
        <span class="step-dot">${index + 1}</span>
        <span class="step-body">
          <span class="step-title"></span>
          <span class="step-detail"></span>
        </span>
        <span class="step-tag" data-step-tag></span>`;
      li.querySelector('.step-title').textContent = step.title;
      li.querySelector('.step-detail').textContent = step.detail || '';
      els.steps.appendChild(li);
    });
  }

  function setStepStatus(stepId, status, tag = '') {
    const row = els.steps.querySelector(`[data-step-id="${CSS.escape(stepId)}"]`);
    if (!row) return;
    row.dataset.status = status;
    const dot = row.querySelector('.step-dot');
    dot.textContent = status === 'done' ? '✓' : status === 'failed' ? '✕' : status === 'ignored' ? '⊘' : (row.dataset.index || '…');
    const tagEl = row.querySelector('[data-step-tag]');
    tagEl.textContent = tag;
  }

  function renderProxyStats(meta, ok) {
    if (!meta) return;
    els.stats.className = `proxy-stats ${ok ? 'proxy-ok' : 'proxy-bad'}`;
    els.stats.textContent = formatProxyMeta(meta);
  }

  async function loadPlan() {
    try {
      const { body } = await getJSON('/api/coordinator/plan');
      if (body?.plan?.length) {
        plan = body.plan;
        renderPlan(plan);
      }
    } catch (error) {
      log('warn', `计划接口不可用，使用内置步骤：${error.message}`);
      renderPlan(plan);
    }
  }

  async function coordinateStep({ step, token, flaky, forceFail, delayMs, signal }) {
    const params = new URLSearchParams({ step, token, flaky: String(flaky), delayMs: String(delayMs) });
    if (forceFail) params.set('forceFail', '1');
    const { httpStatus, body } = await getJSON(`/api/proxy/coordinate?${params.toString()}`, signal);
    return { httpStatus, ...(body || { ok: false, error: 'empty-response' }) };
  }

  async function sendLatePacket(options = {}) {
    const runId = options.runId ?? gate.runId;
    const label = options.label || `late-r${runId}-${Math.floor(Math.random() * 1e6)}`;
    log('info', `发送迟到回包探针 label=${label} delay=650ms（runId=${runId}）`);
    let payload;
    try {
      const result = await getJSON(
        `/api/proxy/packet?label=${encodeURIComponent(label)}&delayMs=650`,
      );
      payload = result.body;
    } catch (error) {
      payload = { ok: false, error: error.message };
    }
    // 核心门控：协调器已关闭或代际过期 -> 回包必须被忽略，绝不写入步骤状态。
    if (!gate.accept(runId)) {
      log('ignore', `已忽略协调器关闭后的回包 ${label}（runId=${runId}，当前 ${gate.snapshot().reason}）`);
      setSessionUI(gate.closed ? 'closed' : 'running', gate.closed ? '已关闭' : '进行中');
      return { ignored: true, label, gate: gate.snapshot() };
    }
    log('ok', `迟到回包在当前会话内被接收 ${label} seq=${payload?.packet?.seq ?? '?'}，代理尝试 ${payload?.proxy?.attempts ?? '?'}`);
    renderProxyStats(payload?.proxy, true);
    setSessionUI('running', '协调进行中');
    return { ignored: false, label, payload };
  }

  function scheduleAutoLatePacket(runId) {
    if (lateTimer) clearTimeout(lateTimer);
    lateTimer = window.setTimeout(() => {
      lateTimer = null;
      void sendLatePacket({ runId, label: `auto-late-r${runId}` });
    }, 420);
  }

  function failAndClose(step, payload) {
    running = false;
    abortController = null;
    gate.close(`step-failed:${step.id}`);
    setSessionUI('closed', `已关闭（步骤 ${step.id} 失败）`);
    els.start.disabled = false;
    els.close.disabled = true;
    renderProxyStats(payload?.proxy, false);
    log('err', `步骤「${step.title}」失败：${payload?.error || 'unknown'}；代理共尝试 ${payload?.proxy?.attempts ?? '?'} 次`);
    log('warn', '指针手势冲突协调器已关闭：此后到达的回包一律忽略');
    hooks.onCoordinatorClosed?.({ reason: `step-failed:${step.id}`, stepId: step.id });
    scheduleAutoLatePacket(gate.runId);
  }

  async function start(options = {}) {
    if (running) return { started: false, reason: 'already-running' };
    if (lateTimer) { clearTimeout(lateTimer); lateTimer = null; }
    await loadPlan();
    const runId = gate.open('user-start');
    const token = `run-${runId}-${Date.now().toString(36)}`;
    const flaky = options.flaky ?? Number(els.flaky.value || '0');
    const force = options.force ?? els.force.checked;
    const delayMs = options.delayMs ?? Number(els.delay.value || '0');

    running = true;
    abortController = new AbortController();
    els.start.disabled = true;
    els.close.disabled = false;
    setSessionUI('running', `协调进行中 #${runId}`);
    log('info', `开启协调会话 runId=${runId} token=${token} flaky=${flaky} forceDirectionFail=${force} delay=${delayMs}ms`);

    for (const step of plan) {
      if (gate.closed || !gate.isCurrent(runId)) {
        log('warn', `会话 #${runId} 已失效，终止计划`);
        return { started: true, aborted: true };
      }
      setStepStatus(step.id, 'running');
      let payload;
      try {
        payload = await coordinateStep({
          step: step.id, token, flaky, forceFail: force && step.id === 'direction',
          delayMs, signal: abortController.signal,
        });
      } catch (error) {
        if (error.name === 'AbortError') {
          log('warn', `步骤 ${step.id} 的请求随协调器关闭被中止`);
          setStepStatus(step.id, 'ignored', 'aborted');
          return { started: true, aborted: true };
        }
        payload = { ok: false, error: error.message };
      }

      // 回包到达时再次过代际/关闭门。
      if (!gate.accept(runId)) {
        log('ignore', `忽略关闭/过期会话 #${runId} 的步骤回包（${step.id}）`);
        setStepStatus(step.id, 'ignored', 'ignored');
        setSessionUI('closed', '已关闭');
        return { started: true, ignoredLate: true };
      }

      renderProxyStats(payload.proxy, payload.ok !== false);
      if (payload.ok === false || payload.httpStatus >= 400) {
        setStepStatus(step.id, 'failed', `attempts=${payload.proxy?.attempts ?? '?'}`);
        failAndClose(step, payload);
        return { started: true, failedStep: step.id };
      }
      setStepStatus(step.id, 'done', `attempts=${payload.proxy?.attempts ?? 1}`);
      log('ok', `步骤「${step.title}」完成：${payload.packet?.verdict ?? 'ok'}；代理重试 ${payload.proxy?.retried ?? 0} 次（${payload.proxy?.attempts ?? 1} 次尝试）`);
    }

    running = false;
    abortController = null;
    els.start.disabled = false;
    els.close.disabled = false;
    setSessionUI('completed', '计划全部完成');
    log('ok', '协调计划全部完成；会话保持开启，可点“关闭协调器”清理');
    return { started: true, completed: true, runId };
  }

  function close(reason = 'user-close') {
    const wasOpen = !gate.closed || running;
    const runId = gate.runId;
    gate.close(reason);
    if (abortController) {
      try { abortController.abort(); } catch { /* noop */ }
      abortController = null;
    }
    running = false;
    els.start.disabled = false;
    els.close.disabled = true;
    setSessionUI('closed', '已关闭');
    if (wasOpen || runId > 0) log('warn', `协调器已关闭（${reason}）：关闭后的回包必须被忽略`);
    hooks.onCoordinatorClosed?.({ reason });
    return runId;
  }

  function reset() {
    if (lateTimer) { clearTimeout(lateTimer); lateTimer = null; }
    if (abortController) { try { abortController.abort(); } catch { /* noop */ } }
    running = false;
    abortController = null;
    Object.assign(gate, new SessionGate());
    els.log.innerHTML = '';
    els.stats.className = 'proxy-stats';
    els.stats.innerHTML = '<span class="proxy-meta-empty">尚未发起代理请求</span>';
    renderPlan(plan);
    setSessionUI('idle', '未开启');
    els.start.disabled = false;
    els.close.disabled = true;
    hooks.resetStage?.();
    log('info', '协调台已重置，手势舞台与列表顺序恢复初始状态');
  }

  function init() {
    renderPlan(FALLBACK_PLAN);
    setSessionUI('idle', '未开启');
    els.start.addEventListener('click', () => { void start(); });
    els.close.addEventListener('click', () => close('user-click'));
    els.reset.addEventListener('click', () => reset());
    els.late.addEventListener('click', () => { void sendLatePacket(); });
    void loadPlan();
  }

  return {
    gate,
    init,
    start,
    close,
    reset,
    sendLatePacket,
    isRunning: () => running,
    getPlan: () => plan.slice(),
    log,
  };
}
