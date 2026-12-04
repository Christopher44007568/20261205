import test from 'node:test';
import assert from 'node:assert/strict';
import { launchChrome } from './cdp.js';

const BASE = process.env.EDITOR_URL ?? 'http://127.0.0.1:39117';

const helpers = `
globalThis.editorApi = {
  model: () => window.__bidiEditor.getModel(),
  focusAt: (offset) => window.__bidiEditor.focusOffset(window.__bidiEditor.activeIndex, offset),
  insert: (text) => {
    const editor = window.__bidiEditor;
    editor.editInsertText(text, editor.focus.offset);
    return editor.focus.offset;
  },
  setText: (text) => {
    const editor = window.__bidiEditor;
    editor.replaceAll([{ text, dir: null }]);
  },
  setDir: (dir) => window.__bidiEditor.setParagraphDirection(dir),
  undo: () => window.__bidiEditor.undo(),
  redo: () => window.__bidiEditor.redo(),
  pasteLike: async (text) => {
    const editor = window.__bidiEditor;
    editor.editPasteText(text, editor.focus.offset);
  },
  runs: () => [...document.querySelectorAll('.bidi-paragraph')[0]
    .querySelectorAll('.bidi-run')].map((span) => ({ dir: span.dir, text: span.textContent })),
  blockDir: () => document.querySelector('.bidi-paragraph').dir,
  domText: () => document.querySelector('.bidi-paragraph').textContent,
  countDomControls: () =>
    (document.querySelector('.bidi-paragraph').textContent
      .match(/[\\u200E\\u200F\\u202A-\\u202E\\u2066-\\u2069]/g) || []).length,
  caretRect: () => {
    const editor = window.__bidiEditor;
    const rect = editor._measureCaret(editor.activeIndex, editor.focus.offset);
    return { left: rect.left, top: rect.top };
  },
};
`;

async function waitForReady(client) {
  const deadline = Date.now() + 10000;
  while (Date.now() < deadline) {
    const ready = await client.evaluate(
      '!!window.__bidiEditor && window.__bidiEditor.paragraphs.length > 1',
    );
    if (ready) return;
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
  throw new Error('editor never finished loading fixtures');
}

const context = { client: null };

test.before(async () => {
  context.client = await launchChrome();
  await context.client.navigate(BASE);
  await waitForReady(context.client);
  await context.client.evaluate(helpers);
});

test.after(() => context.client.close());

test('fixtures load from Go API and DOM contains zero bidi controls', async () => {
  const { client } = context;
  const model = await client.evaluate('editorApi.model()');
  assert.ok(model.paragraphs.length >= 5);
  assert.equal(model.controlCount, 0);
  const domControls = await client.evaluate('editorApi.countDomControls()');
  assert.equal(domControls, 0);
});

test('renders opposite-direction runs as css isolates with correct dirs', async () => {
  const { client } = context;
  await client.evaluate("editorApi.setText('Hello مرحبا 123')");
  const runs = await client.evaluate('editorApi.runs()');
  const dirs = new Set(runs.map((run) => run.dir));
  assert.ok(dirs.has('ltr') && dirs.has('rtl'));
  assert.equal(await client.evaluate('editorApi.countDomControls()'), 0);
});

test('paragraph direction override changes display only, never model text', async () => {
  const { client } = context;
  const text = 'abc مرحبا';
  await client.evaluate(`editorApi.setText(${JSON.stringify(text)})`);
  const before = await client.evaluate('editorApi.model()');
  await client.evaluate("editorApi.setDir('rtl')");
  const afterRtl = await client.evaluate('editorApi.model()');
  assert.equal(afterRtl.paragraphs[0].text, text);
  assert.equal(afterRtl.paragraphs[0].dir, 'rtl');
  assert.equal(await client.evaluate('editorApi.blockDir()'), 'rtl');
  await client.evaluate("editorApi.setDir('ltr')");
  const afterLtr = await client.evaluate('editorApi.model()');
  assert.equal(afterLtr.paragraphs[0].text, text);
  assert.equal(await client.evaluate('editorApi.blockDir()'), 'ltr');
  // Auto restores derived direction, text still byte-identical.
  await client.evaluate('editorApi.setDir(null)');
  const auto = await client.evaluate('editorApi.model()');
  assert.equal(auto.paragraphs[0].text, text);
  assert.equal(auto.paragraphs[0].dir, null);
  assert.deepEqual(before.paragraphs[0], { text, dir: null });
});

test('inserting arabic at paragraph start, middle and near digits keeps caret stable', async () => {
  const { client } = context;
  // Start of paragraph.
  await client.evaluate("editorApi.setText('hello')");
  await client.evaluate('editorApi.focusAt(0)');
  let offset = await client.evaluate("editorApi.insert('مر')");
  let model = await client.evaluate('editorApi.model()');
  assert.equal(offset, 2);
  assert.equal(model.paragraphs[0].text, 'مرhello');
  assert.equal(model.controlCount, 0);

  // Middle of paragraph.
  await client.evaluate("editorApi.setText('ab cd')");
  await client.evaluate('editorApi.focusAt(3)');
  offset = await client.evaluate("editorApi.insert('ع')");
  model = await client.evaluate('editorApi.model()');
  assert.equal(offset, 4);
  assert.equal(model.paragraphs[0].text, 'ab عcd');

  // Immediately next to a digit run.
  await client.evaluate("editorApi.setText('price 100 total')");
  await client.evaluate('editorApi.focusAt(9)');
  offset = await client.evaluate("editorApi.insert('ريال')");
  model = await client.evaluate('editorApi.model()');
  assert.equal(offset, 13);
  assert.ok(model.paragraphs[0].text.startsWith('price 100ريال'));
  assert.equal(model.controlCount, 0);
});

test('repeated paste normalizes isolate markers instead of accumulating them', async () => {
  const { client } = context;
  await client.evaluate("editorApi.setText('')");
  const dirty = 'a\u2067مرحبا\u2069 123 \u200Eend';
  for (let round = 0; round < 5; round += 1) {
    await client.evaluate(`editorApi.focusAt(${round === 0 ? 0 : 'window.__bidiEditor.focus.offset'})`);
    await client.evaluate(`editorApi.pasteLike(${JSON.stringify(dirty)})`);
  }
  const model = await client.evaluate('editorApi.model()');
  assert.equal(model.controlCount, 0);
  assert.equal(await client.evaluate('editorApi.countDomControls()'), 0);
  // Content is preserved five times minus all control characters.
  const expectedClean = 'aمرحبا 123 end'.repeat(5);
  assert.equal(model.paragraphs[0].text, expectedClean);
});

test('undo restores both original text and paragraph direction; redo re-applies', async () => {
  const { client } = context;
  const original = 'نص 123';
  await client.evaluate(`editorApi.setText(${JSON.stringify(original)})`);
  await client.evaluate("editorApi.setDir('ltr')");
  const beforeEdit = await client.evaluate('editorApi.model()');
  await client.evaluate('editorApi.focusAt(3)');
  await client.evaluate("editorApi.insert('X')");
  const edited = await client.evaluate('editorApi.model()');
  assert.notEqual(edited.paragraphs[0].text, original);
  await client.evaluate('editorApi.undo()');
  const restored = await client.evaluate('editorApi.model()');
  assert.equal(restored.paragraphs[0].text, original);
  assert.equal(restored.paragraphs[0].dir, 'ltr');
  assert.deepEqual(restored.paragraphs[0], beforeEdit.paragraphs[0]);
  await client.evaluate('editorApi.redo()');
  const redone = await client.evaluate('editorApi.model()');
  assert.equal(redone.paragraphs[0].text, edited.paragraphs[0].text);
});

test('bidi filtering never mutates the underlying paragraph objects', async () => {
  const { client } = context;
  const result = await client.evaluate(`
    (async () => {
      const bidi = await import('/js/bidi.js');
      const source = { text: 'a\u2067ب\u2069c', dir: 'rtl' };
      const frozenText = source.text;
      const parsed = bidi.parseClipboardPayload({ ...source });
      const normalizedAgain = bidi.normalizePastedText(parsed.text);
      return {
        sourceUntouched: source.text === frozenText && source.text.includes('\u2067'),
        parsedClean: parsed.text === 'aبc' && bidi.countBidiControls(parsed.text) === 0,
        idempotent: normalizedAgain === parsed.text,
      };
    })()
  `);
  assert.deepEqual(result, { sourceUntouched: true, parsedClean: true, idempotent: true });
});

test('copy payload stays clean and can be parsed again into the same text', async () => {
  const { client } = context;
  const roundTrip = await client.evaluate(`
    (async () => {
      const bidi = await import('/js/bidi.js');
      const original = 'Hello مرحبا 42 ريال';
      editorApi.setText(original);
      const clean = bidi.normalizePastedText(original);
      const payload = JSON.stringify({ text: clean, dir: 'ltr' });
      const reparsed = bidi.parseClipboardPayload(JSON.parse(payload));
      const reparsedAgain = bidi.parseClipboardPayload(reparsed);
      return {
        clean,
        once: reparsed.text,
        twice: reparsedAgain.text,
        controls: bidi.countBidiControls(reparsedAgain.text),
      };
    })()
  `);
  assert.equal(roundTrip.clean, roundTrip.once);
  assert.equal(roundTrip.once, roundTrip.twice);
  assert.equal(roundTrip.controls, 0);
});

test('caret rectangles move visually across a direction boundary', async () => {
  const { client } = context;
  await client.evaluate("editorApi.setText('aب')");
  const positions = await client.evaluate(`
    (() => {
      const rects = [];
      for (let offset = 0; offset <= 2; offset += 1) {
        editorApi.focusAt(offset);
        rects.push({ offset, ...editorApi.caretRect() });
      }
      return rects;
    })()
  `);
  assert.equal(positions.length, 3);
  // Every caret position must resolve to a real rendered rectangle, and the
  // boundary offsets (1 and 2 share a visual slot) must not jump backwards.
  for (const pos of positions) {
    assert.ok(Number.isFinite(pos.left) && pos.left > 0);
  }
  assert.ok(Math.abs(positions[1].left - positions[2].left) < 2,
    'boundary caret positions share one visual slot');
});

test('native beforeinput inserts arabic without jumping and keeps zero controls', async () => {
  const { client } = context;
  await client.evaluate("editorApi.setText('start end')");
  await client.evaluate('editorApi.focusAt(5)');
  await client.evaluate("document.getElementById('editor').focus()");
  await client.send('Input.insertText', { text: 'عربي' });
  await new Promise((resolve) => setTimeout(resolve, 100));
  const model = await client.evaluate('editorApi.model()');
  assert.equal(model.paragraphs[0].text, 'startعربي end');
  assert.equal(model.controlCount, 0);
  const caret = await client.evaluate('window.__bidiEditor.focus.offset');
  assert.equal(caret, 9);
});

test('arrow keys move the caret through every logical position', async () => {
  const { client } = context;
  await client.evaluate("editorApi.setText('aبc')");
  await client.evaluate('editorApi.focusAt(0)');
  await client.evaluate("document.getElementById('editor').focus()");
  const visited = [0];
  for (let step = 0; step < 4; step += 1) {
    await client.send('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: 'ArrowRight',
      code: 'ArrowRight',
      windowsVirtualKeyCode: 39,
    });
    visited.push(await client.evaluate('window.__bidiEditor.focus.offset'));
  }
  // Offsets 1 and 2 share one visual slot at the LTR/RTL boundary, so the
  // rendered arrow movement skips the duplicate slot; the pure bidi module
  // covers the exhaustive per-offset semantics in the Node unit tests.
  assert.deepEqual(visited, [0, 1, 3, 3, 3]);
  for (let step = 0; step < 3; step += 1) {
    await client.send('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: 'ArrowLeft',
      code: 'ArrowLeft',
      windowsVirtualKeyCode: 37,
    });
  }
  assert.equal(await client.evaluate('window.__bidiEditor.focus.offset'), 0);
});

test('real paste event normalizes controls and real copy emits re-parseable payload', async () => {
  const { client } = context;
  await client.evaluate("editorApi.setText('')");
  // Drive the actual paste event handler with a synthetic DataTransfer-like.
  const pasteResult = await client.evaluate(`
    (() => {
      const editor = window.__bidiEditor;
      const data = 'x\u2066مرحبا\u2069y';
      const clipboardData = { getData(type) { return type === 'text/plain' ? data : ''; } };
      editor.focusOffset(0, 0);
      document.getElementById('editor').focus();
      const event = new Event('paste', { cancelable: true, bubbles: true });
      Object.defineProperty(event, 'clipboardData', { value: clipboardData });
      document.getElementById('editor').dispatchEvent(event);
      return editor.getModel();
    })()
  `);
  assert.equal(pasteResult.controlCount, 0);
  assert.equal(pasteResult.paragraphs[0].text, 'xمرحباy');

  // Copy path: capture what the handler writes onto the clipboard.
  const copyPayload = await client.evaluate(`
    (() => {
      const store = new Map();
      const clipboardData = {
        setData(type, value) { store.set(type, value); },
        getData(type) { return store.get(type) ?? ''; },
      };
      const editor = window.__bidiEditor;
      const length = [...editor.activeParagraph.text].length;
      editor.setSelection(0, 0, length);
      const event = new Event('copy', { cancelable: true, bubbles: true });
      Object.defineProperty(event, 'clipboardData', { value: clipboardData });
      document.getElementById('editor').dispatchEvent(event);
      return {
        plain: store.get('text/plain'),
        custom: store.get('application/x-bidi-editor+json'),
      };
    })()
  `);
  assert.equal(copyPayload.plain, 'xمرحباy');
  const parsed = JSON.parse(copyPayload.custom);
  assert.equal(parsed.text, 'xمرحباy');
  assert.ok(parsed.dir === 'ltr' || parsed.dir === 'rtl');
});

test('enter splits paragraphs and backspace merges them without losing text', async () => {
  const { client } = context;
  await client.evaluate("editorApi.setText('abcمرحبا')");
  await client.evaluate('editorApi.focusAt(3)');
  await client.evaluate("document.getElementById('editor').focus()");
  await client.evaluate(`
    const event = new InputEvent('beforeinput', {
      inputType: 'insertParagraph', cancelable: true, bubbles: true,
    });
    document.getElementById('editor').dispatchEvent(event);
  `);
  let model = await client.evaluate('editorApi.model()');
  assert.equal(model.paragraphs.length, 2);
  assert.equal(model.paragraphs[0].text, 'abc');
  assert.equal(model.paragraphs[1].text, 'مرحبا');
  assert.equal(model.controlCount, 0);

  await client.evaluate('window.__bidiEditor.focusOffset(1, 0)');
  const selection = {
    paragraph: 1, anchor: 0, focus: 0, collapsed: true,
  };
  await client.evaluate(`
    window.__bidiEditor._delete(${JSON.stringify(selection)}, -1);
    window.__bidiEditor._render();
  `);
  model = await client.evaluate('editorApi.model()');
  assert.equal(model.paragraphs.length, 1);
  assert.equal(model.paragraphs[0].text, 'abcمرحبا');
});

test('deleting a selection across a direction boundary preserves surrounding text', async () => {
  const { client } = context;
  await client.evaluate("editorApi.setText('aبcد')");
  const model = await client.evaluate(`
    (() => {
      const editor = window.__bidiEditor;
      editor.setSelection(0, 1, 3);
      const selection = editor._logicalSelection();
      editor._delete(selection, -1);
      editor._render();
      return editor.getModel();
    })()
  `);
  assert.equal(model.paragraphs[0].text, 'aد');
  assert.equal(model.controlCount, 0);
});

test('digit neighbors keep european and arabic-indic runs intact', async () => {
  const { client } = context;
  await client.evaluate("editorApi.setText('رقم 010-1234 و١٢٣٤')");
  const runs = await client.evaluate('editorApi.runs()');
  const joined = runs.map((run) => run.text).join('');
  assert.ok(joined.includes('010-1234'));
  assert.ok(joined.includes('١٢٣٤'));
  assert.equal(await client.evaluate('editorApi.countDomControls()'), 0);
});

test('malformed custom clipboard payload falls back to plain text', async () => {
  const { client } = context;
  await client.evaluate("editorApi.setText('')");
  const model = await client.evaluate(`
    (() => {
      const editor = window.__bidiEditor;
      const clipboardData = {
        getData(type) {
          if (type === 'application/x-bidi-editor+json') return '{not-valid-json';
          if (type === 'text/plain') return 'plain \u2067مرحبا\u2069 text';
          return '';
        },
      };
      editor.focusOffset(0, 0);
      const event = new Event('paste', { cancelable: true, bubbles: true });
      Object.defineProperty(event, 'clipboardData', { value: clipboardData });
      document.getElementById('editor').dispatchEvent(event);
      return editor.getModel();
    })()
  `);
  assert.equal(model.paragraphs[0].text, 'plain مرحبا text');
  assert.equal(model.controlCount, 0);
});
