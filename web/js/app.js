import { BidiEditor } from './editor.js';
import { baseDirection } from './bidi.js';

const root = document.getElementById('editor');
const editor = new BidiEditor(root);

async function loadFixtures() {
  const response = await fetch('/api/paragraphs');
  if (!response.ok) throw new Error(`fixture request failed: ${response.status}`);
  const payload = await response.json();
  editor.loadParagraphs(payload.paragraphs);
}

function refreshInspector() {
  const model = editor.getModel();
  document.getElementById('stat-paragraphs').textContent = String(model.paragraphs.length);
  document.getElementById('stat-controls').textContent = String(model.controlCount);
  const active = editor.activeParagraph;
  const effective = active?.dir ?? (active ? baseDirection(active.text) : '-');
  document.getElementById('stat-dir').textContent = active
    ? `${effective}${active.dir ? '（覆盖）' : '（自动）'}`
    : '-';
  document.getElementById('stat-model').textContent =
    JSON.stringify(model.paragraphs, null, 2);
}

document.getElementById('dir-ltr').addEventListener('click', () => {
  editor.setParagraphDirection('ltr');
});
document.getElementById('dir-rtl').addEventListener('click', () => {
  editor.setParagraphDirection('rtl');
});
document.getElementById('dir-auto').addEventListener('click', () => {
  editor.setParagraphDirection(null);
});
document.getElementById('undo').addEventListener('click', () => editor.undo());
document.getElementById('redo').addEventListener('click', () => editor.redo());
document.getElementById('reload').addEventListener('click', () => loadFixtures());

root.addEventListener('input', refreshInspector);
root.addEventListener('keyup', refreshInspector);
root.addEventListener('mouseup', refreshInspector);

loadFixtures()
  .then(refreshInspector)
  .catch((error) => {
    root.textContent = '加载测试段落失败：' + error.message;
  });

// Expose for end-to-end tests.
window.__bidiEditor = editor;
window.__refreshInspector = refreshInspector;
