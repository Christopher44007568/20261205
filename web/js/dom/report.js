// Rendering helpers for status messages, validation issues, analysis report
// and the read-only local theme list.

export function setStatus(message, kind = 'info') {
  const node = document.getElementById('status-message');
  node.textContent = message;
  node.className = `status ${kind}`;
}

export function setBanner(message) {
  document.getElementById('session-banner').textContent = message;
}

export function renderIssues(issues) {
  const container = document.getElementById('issue-list');
  if (!issues || issues.length === 0) {
    container.hidden = true;
    container.replaceChildren();
    return;
  }
  const list = document.createElement('ul');
  for (const issue of issues) {
    const item = document.createElement('li');
    item.textContent = `${issue.path}: ${issue.message} [${issue.code}]`;
    list.appendChild(item);
  }
  container.replaceChildren(document.createTextNode(`校验问题 ${issues.length} 项：`), list);
  container.hidden = false;
}

export function renderReport(report) {
  const summary = document.getElementById('report-summary');
  summary.replaceChildren(
    pill(`场景：${scenarioLabel(report.scenario)}`, 'muted'),
    pill(`通过 ${report.passed}`, 'pass'),
    pill(`失败 ${report.failed}`, report.failed ? 'fail' : 'pass'),
    pill(`隐藏跳过 ${report.hiddenSkipped}`, 'muted'),
    pill(`强制颜色 ${report.forcedColorsActive ? '开' : '关'}`, 'muted')
  );

  const list = document.getElementById('report-findings');
  list.replaceChildren();
  for (const finding of report.findings) {
    list.appendChild(renderFinding(finding));
  }
}

function renderFinding(finding) {
  const item = document.createElement('li');
  item.className = `finding ${finding.status}`;

  const head = document.createElement('div');
  head.className = 'finding-head';
  const name = document.createElement('span');
  name.textContent = finding.label;
  const badge = pill(finding.status === 'pass' ? '通过' : '失败', finding.status);
  head.append(name, badge);

  const meta = document.createElement('div');
  meta.className = 'meta';
  const occluded = Math.round(finding.occlusion.ratio * 100);
  meta.textContent =
    `对比度 ${finding.contrast}:1（要求 ${finding.contrastRequired}:1） · ` +
    `轮廓可见 ${occluded}% · 背景 ${finding.background}` +
    (finding.forcedColor ? ' · 系统强制颜色' : '');

  item.append(head, meta);
  for (const problem of finding.problems) {
    const p = document.createElement('p');
    p.className = 'problem';
    const blocker = problem.code === 'occluded' && finding.occlusion.blockers.length
      ? `（遮挡元素：${finding.occlusion.blockers.map((b) => b.id).join(', ')}）`
      : '';
    p.textContent = `${problem.message}${blocker}`;
    item.appendChild(p);
  }
  return item;
}

export function renderThemes(themes) {
  const list = document.getElementById('theme-list');
  list.replaceChildren();
  for (const theme of themes) {
    const item = document.createElement('li');
    const swatch = document.createElement('span');
    swatch.className = 'theme-swatch';
    swatch.style.background = theme.surface;
    item.append(swatch, document.createTextNode(`${theme.name} · 表面 ${theme.surface} · 只读: ${theme.production}`));
    list.appendChild(item);
  }
}

function pill(text, kind) {
  const span = document.createElement('span');
  span.className = `pill ${kind}`;
  span.textContent = text;
  return span;
}

function scenarioLabel(scenario) {
  return { keyboard: '键盘', mouse: '鼠标', touch: '触摸', highContrast: '高对比度' }[scenario] || scenario;
}
