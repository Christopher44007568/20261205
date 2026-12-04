export const PANEL_STYLES = `
  :host {
    all: initial;
    position: fixed;
    top: 12px;
    right: 12px;
    width: 380px;
    max-height: calc(100vh - 24px);
    z-index: 2147483647;
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 12px;
    color: #e5e7eb;
  }
  .shell {
    display: flex;
    flex-direction: column;
    max-height: calc(100vh - 24px);
    background: #111827;
    border: 1px solid #374151;
    border-radius: 10px;
    overflow: hidden;
    box-shadow: 0 12px 32px rgba(0,0,0,.45);
  }
  header {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 12px;
    background: #1f2937;
    border-bottom: 1px solid #374151;
  }
  header strong { font-size: 13px; color: #f9fafb; }
  .spacer { flex: 1; }
  button, select, input {
    font: inherit;
    color: #e5e7eb;
    background: #374151;
    border: 1px solid #4b5563;
    border-radius: 6px;
    padding: 4px 8px;
  }
  button { cursor: pointer; }
  button:hover { background: #4b5563; }
  button.active { border-color: #22d3ee; color: #22d3ee; }
  .body { overflow: auto; padding: 10px 12px; }
  .row { display: flex; align-items: center; gap: 6px; margin-bottom: 8px; }
  .row label { color: #9ca3af; white-space: nowrap; }
  .grow { flex: 1; min-width: 0; }
  ul { list-style: none; margin: 0; padding: 0; }
  li.node {
    display: flex;
    gap: 6px;
    align-items: center;
    padding: 5px 6px;
    border-radius: 6px;
    cursor: pointer;
  }
  li.node:hover { background: #1f2937; }
  li.node.selected { background: #0e3a46; outline: 1px solid #22d3ee; }
  li.node.hidden-node { opacity: .55; }
  .badge {
    padding: 1px 5px;
    border-radius: 999px;
    font-size: 10px;
    border: 1px solid #4b5563;
  }
  .badge.sc { color: #a5f3fc; border-color: #155e75; }
  .badge.clip { color: #fcd34d; border-color: #92400e; }
  .badge.scroll { color: #c4b5fd; border-color: #5b21b6; }
  .badge.hidden { color: #fca5a5; border-color: #991b1b; }
  .section { margin: 12px 0 4px; color: #93c5fd; font-weight: 600; }
  .chain li, .occlude li {
    padding: 4px 6px;
    border-left: 2px solid #374151;
    margin-bottom: 4px;
    background: #1f2937;
    border-radius: 0 6px 6px 0;
  }
  .muted { color: #9ca3af; }
  .danger { color: #f87171; }
  .ok { color: #6ee7b7; }
  table { width: 100%; border-collapse: collapse; }
  td { padding: 3px 4px; vertical-align: top; border-bottom: 1px solid #1f2937; }
  td:first-child { color: #9ca3af; width: 42%; }
  footer {
    padding: 8px 12px;
    border-top: 1px solid #374151;
    background: #1f2937;
    color: #9ca3af;
    word-break: break-all;
  }
  .draft { border-left-color: #f59e0b !important; }
`;

export function panelSkeleton() {
  return `
    <div class="shell">
      <header>
        <strong>浮层层级调试器</strong>
        <span class="spacer"></span>
        <button id="pickBtn">拾取元素</button>
        <button id="closeBtn">×</button>
      </header>
      <div class="body">
        <div class="row">
          <label><input type="checkbox" id="hideHidden"> 筛选隐藏节点</label>
          <span class="spacer"></span>
          <span class="muted" id="stats"></span>
        </div>
        <div class="row">
          <input class="grow" id="filterInput" placeholder="按标签筛选…">
          <button id="remeasureBtn">重测遮挡</button>
        </div>
        <ul id="nodeList"></ul>
        <div class="section">选中元素</div>
        <div id="detail"><span class="muted">未选择元素</span></div>
        <div class="section">影响遮挡的祖先链 / 层叠上下文</div>
        <ul class="chain" id="chainList"></ul>
        <div class="section">实际遮挡关系</div>
        <ul class="occlude" id="occludeList"></ul>
        <div class="section">已取消任务的暂存草稿</div>
        <ul class="chain" id="draftList"></ul>
      </div>
      <footer id="serverInfo">server: 检测中…</footer>
    </div>
  `;
}
