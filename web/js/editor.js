// Mixed-direction editor: model text never contains bidi control characters.
// Direction is expressed only with CSS isolates at render time, so paragraph
// direction overrides change display without touching character content.

import {
  baseDirection,
  bidiRuns,
  normalizePastedText,
  parseClipboardPayload,
  countBidiControls,
} from './bidi.js';

const MIME = 'application/x-bidi-editor+json';

// A paragraph is an immutable-ish record; every edit produces a new object so
// filtering/undo code can never corrupt the underlying shared data.
function createParagraph(text = '', dir = null) {
  return {
    text: String(text),
    // null means "auto": derive from the first strong character.
    dir: dir === 'ltr' || dir === 'rtl' ? dir : null,
  };
}

function effectiveDir(paragraph) {
  return paragraph.dir ?? baseDirection(paragraph.text);
}

// Apply a pure text transform to a paragraph without mutating the input.
function withText(paragraph, text) {
  return { text: String(text), dir: paragraph.dir };
}

function withDir(paragraph, dir) {
  return { text: paragraph.text, dir };
}

export class BidiEditor {
  constructor(rootEl) {
    this.root = rootEl;
    this.paragraphs = [createParagraph('')];
    this.activeIndex = 0;
    this.anchor = { paragraph: 0, offset: 0 };
    this.focus = { paragraph: 0, offset: 0 };
    this.undoStack = [];
    this.redoStack = [];
    this._render();
    this._bindEvents();
  }

  get activeParagraph() {
    return this.paragraphs[this.activeIndex];
  }

  // Snapshot must capture text AND paragraph direction so undo restores both.
  _snapshot(label) {
    return {
      label,
      paragraphs: this.paragraphs.map((p) => ({ ...p })),
      activeIndex: this.activeIndex,
      anchor: { ...this.anchor },
      focus: { ...this.focus },
    };
  }

  _commit(label = 'edit') {
    this.undoStack.push(this._snapshot(label));
    if (this.undoStack.length > 200) this.undoStack.shift();
    this.redoStack.length = 0;
    this._render();
  }

  _restore(snapshot) {
    this.paragraphs = snapshot.paragraphs.map((p) => ({ ...p }));
    this.activeIndex = snapshot.activeIndex;
    this.anchor = { ...snapshot.anchor };
    this.focus = { ...snapshot.focus };
    this._render();
  }

  // Render every paragraph as a contenteditable block whose runs are wrapped
  // in CSS isolates. No bidi control characters are ever written to the DOM.
  _render() {
    const hadFocus = document.activeElement === this.root;
    this.root.innerHTML = '';
    this.root.classList.add('bidi-editor');
    this.paragraphs.forEach((paragraph, index) => {
      const block = document.createElement('div');
      block.className = 'bidi-paragraph';
      block.dataset.index = String(index);
      const dir = effectiveDir(paragraph);
      block.dir = dir;
      block.spellcheck = false;
      const runs = bidiRuns(paragraph.text, dir);
      if (runs.length === 0) {
        block.appendChild(document.createElement('br'));
      }
      for (const run of runs) {
        const span = document.createElement('span');
        span.className = 'bidi-run';
        span.dir = run.dir;
        span.style.unicodeBidi = 'isolate';
        span.textContent = run.text;
        block.appendChild(span);
      }
      this.root.appendChild(block);
    });
    if (hadFocus) this.focusOffset(this.focus.paragraph, this.focus.offset);
  }

  // Walk rendered text nodes in logical order, recording the DOM location of
  // every logical character offset for the active paragraph.
  _domPositions(paragraphIndex) {
    const block = this.root.querySelector(`[data-index="${paragraphIndex}"]`);
    const positions = [{ node: block, offset: 0 }];
    if (!block) return positions;
    let cursor = 0;
    const walker = document.createTreeWalker(block, NodeFilter.SHOW_TEXT);
    let node = walker.nextNode();
    while (node) {
      const len = [...node.textContent].length;
      for (let i = 1; i <= len; i += 1) {
        cursor += 1;
        positions[cursor] = { node, offset: i };
      }
      node = walker.nextNode();
    }
    // Empty paragraph: caret goes before the <br>.
    if (positions.length === 1) positions[0] = { node: block, offset: 0 };
    return positions;
  }

  focusOffset(paragraphIndex, offset) {
    const positions = this._domPositions(paragraphIndex);
    const clamped = Math.max(0, Math.min(offset, positions.length - 1));
    const target = positions[clamped] ?? positions[0];
    const range = document.createRange();
    range.setStart(target.node, target.offset);
    range.collapse(true);
    const selection = window.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    this.focus = { paragraph: paragraphIndex, offset: clamped };
    this.anchor = { ...this.focus };
  }

  // Explicit non-collapsed selection in logical offsets, used by tests and
  // future keyboard selection gestures.
  setSelection(paragraphIndex, start, end) {
    const positions = this._domPositions(paragraphIndex);
    const clamp = (value) => Math.max(0, Math.min(value, positions.length - 1));
    const startPos = positions[clamp(start)];
    const endPos = positions[clamp(end)];
    const range = document.createRange();
    range.setStart(startPos.node, startPos.offset);
    range.setEnd(endPos.node, endPos.offset);
    const selection = window.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    this.anchor = { paragraph: paragraphIndex, offset: clamp(start) };
    this.focus = { paragraph: paragraphIndex, offset: clamp(end) };
  }

  // Resolve the current selection back into logical paragraph offsets.
  _logicalSelection() {
    const selection = window.getSelection();
    if (!selection.rangeCount) return null;
    const range = selection.getRangeAt(0);
    const block = range.startContainer.nodeType === Node.ELEMENT_NODE
      ? range.startContainer.closest('.bidi-paragraph')
      : range.startContainer.parentElement.closest('.bidi-paragraph');
    if (!block || !this.root.contains(block)) return null;
    const paragraphIndex = Number(block.dataset.index);
    const positions = this._domPositions(paragraphIndex);
    const startOffset = this._nearestLogicalOffset(positions, range.startContainer, range.startOffset);
    const endNode = selection.isCollapsed ? range.startContainer : range.endContainer;
    const endDomOffset = selection.isCollapsed ? range.startOffset : range.endOffset;
    const endOffset = this._nearestLogicalOffset(positions, endNode, endDomOffset);
    return {
      paragraph: paragraphIndex,
      anchor: startOffset,
      focus: endOffset,
      collapsed: selection.isCollapsed,
    };
  }

  _nearestLogicalOffset(positions, node, domOffset) {
    let best = 0;
    for (let i = 0; i < positions.length; i += 1) {
      const pos = positions[i];
      if (pos.node === node && pos.offset <= domOffset) best = i;
    }
    return best;
  }

  _bindEvents() {
    this.root.addEventListener('beforeinput', (event) => this._onBeforeInput(event));
    this.root.addEventListener('keydown', (event) => this._onKeyDown(event));
    this.root.addEventListener('paste', (event) => this._onPaste(event));
    this.root.addEventListener('copy', (event) => this._onCopy(event));
    this.root.addEventListener('cut', (event) => this._onCopy(event));
  }

  _onBeforeInput(event) {
    // We fully own mutations: block the browser from editing our isolate DOM.
    event.preventDefault();
    const selection = this._logicalSelection();
    if (!selection) return;
    if (event.inputType === 'insertParagraph' || event.inputType === 'insertLineBreak') {
      this._insertParagraph(selection);
    } else if (event.inputType.startsWith('delete')) {
      this._delete(selection, event.inputType === 'deleteContentBackward' ? -1 : 1);
    } else {
      const data = normalizePastedText(event.data ?? '');
      if (data) this._insertText(selection, data);
    }
    this._commit();
  }

  _selectionBounds(selection) {
    return {
      start: Math.min(selection.anchor, selection.focus),
      end: Math.max(selection.anchor, selection.focus),
    };
  }

  _insertText(selection, text) {
    const index = selection.paragraph;
    const paragraph = this.paragraphs[index];
    const { start, end } = this._selectionBounds(selection);
    const next = paragraph.text.slice(0, start) + text + paragraph.text.slice(end);
    this.paragraphs[index] = withText(paragraph, next);
    this.activeIndex = index;
    this.anchor = this.focus = { paragraph: index, offset: start + [...text].length };
  }

  _insertParagraph(selection) {
    const index = selection.paragraph;
    const paragraph = this.paragraphs[index];
    const { start, end } = this._selectionBounds(selection);
    const left = paragraph.text.slice(0, start);
    const right = paragraph.text.slice(end);
    this.paragraphs[index] = withText(paragraph, left);
    const inserted = createParagraph(right, null);
    this.paragraphs.splice(index + 1, 0, inserted);
    this.activeIndex = index + 1;
    this.anchor = this.focus = { paragraph: index + 1, offset: 0 };
  }

  _delete(selection, direction) {
    const index = selection.paragraph;
    const paragraph = this.paragraphs[index];
    const { start, end } = this._selectionBounds(selection);
    if (start !== end) {
      this.paragraphs[index] = withText(paragraph, paragraph.text.slice(0, start) + paragraph.text.slice(end));
      this.anchor = this.focus = { paragraph: index, offset: start };
      return;
    }
    const chars = [...paragraph.text];
    if (direction === -1 && start === 0) {
      if (index === 0) return;
      const previous = this.paragraphs[index - 1];
      const mergeOffset = [...previous.text].length;
      this.paragraphs[index - 1] = withText(previous, previous.text + paragraph.text);
      this.paragraphs.splice(index, 1);
      this.activeIndex = index - 1;
      this.anchor = this.focus = { paragraph: index - 1, offset: mergeOffset };
      return;
    }
    if (direction === 1 && start === chars.length) {
      if (index >= this.paragraphs.length - 1) return;
      const nextParagraph = this.paragraphs[index + 1];
      this.paragraphs[index] = withText(paragraph, paragraph.text + nextParagraph.text);
      this.paragraphs.splice(index + 1, 1);
      this.anchor = this.focus = { paragraph: index, offset: start };
      return;
    }
    const removeAt = direction === -1 ? start - 1 : start;
    chars.splice(removeAt, 1);
    this.paragraphs[index] = withText(paragraph, chars.join(''));
    this.anchor = this.focus = { paragraph: index, offset: direction === -1 ? start - 1 : start };
  }

  _onKeyDown(event) {
    const selection = this._logicalSelection();
    if (!selection) return;
    const mod = event.ctrlKey || event.metaKey;
    if (mod && event.key.toLowerCase() === 'z') {
    event.preventDefault();
    event.shiftKey ? this.redo() : this.undo();
    return;
    }
    if (mod && event.key.toLowerCase() === 'y') {
    event.preventDefault();
    this.redo();
    return;
    }
    if (mod && event.shiftKey && (event.key === 'ArrowLeft' || event.key === 'ArrowRight')) {
    event.preventDefault();
    this.setParagraphDirection(event.key === 'ArrowLeft' ? 'rtl' : 'ltr');
    return;
    }
    if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
    event.preventDefault();
    this._visualArrow(selection, event.key);
    }
  }

  _visualArrow(selection, key) {
    // Use rendered caret rectangles: the next visual position is the candidate
    // whose rect lies immediately to the left/right of the current one. This
    // keeps movement consistent across direction boundaries and wrapped lines.
    const index = selection.paragraph;
    const current = this._caretRect();
    const positions = this._domPositions(index);
    const maxOffset = positions.length - 1;
    if (!current) {
      this.focusOffset(index, Math.max(0, Math.min(maxOffset, selection.focus)));
      return;
    }
    const candidates = [];
    for (let offset = 0; offset <= maxOffset; offset += 1) {
      if (offset === selection.focus) continue;
      const rect = this._measureCaret(index, offset);
      if (!rect) continue;
      const sameLine = Math.abs(rect.top - current.top) < rect.height * 0.6;
      if (!sameLine) continue;
      const horizontal = rect.left - current.left;
      if (key === 'ArrowLeft' && horizontal < -1) candidates.push({ offset, distance: -horizontal });
      if (key === 'ArrowRight' && horizontal > 1) candidates.push({ offset, distance: horizontal });
    }
    candidates.sort((a, b) => a.distance - b.distance);
    const target = candidates[0]?.offset ?? Math.max(0, Math.min(
      maxOffset,
      selection.focus + (key === 'ArrowRight' ? 1 : -1),
    ));
    this.focusOffset(index, target);
  }

  _caretRect() {
    const selection = window.getSelection();
    if (!selection.rangeCount) return null;
    const rect = selection.getRangeAt(0).getBoundingClientRect();
    return rect.width || rect.height ? rect : this._measureCaret(this.activeIndex, this.focus.offset);
  }

  _measureCaret(paragraphIndex, offset) {
    const positions = this._domPositions(paragraphIndex);
    const target = positions[Math.min(offset, positions.length - 1)];
    if (!target) return null;
    const range = document.createRange();
    range.setStart(target.node, target.offset);
    range.collapse(true);
    const rects = range.getClientRects();
    const rect = rects[0] ?? range.getBoundingClientRect();
    if (rect && (rect.width || rect.height)) return rect;
    // A collapsed range at offset 0 can report a zero-size rect; use the
    // block's content box origin as the fallback caret position.
    const block = this.root.querySelector(`[data-index="${paragraphIndex}"]`);
    if (block) {
    const blockRect = block.getBoundingClientRect();
    const styles = window.getComputedStyle(block);
    return {
      left: blockRect.left + parseFloat(styles.paddingLeft),
      top: blockRect.top + parseFloat(styles.paddingTop),
      height: parseFloat(styles.lineHeight) || blockRect.height,
    };
    }
    return rect;
  }

  // Paragraph direction override: display-only, model text stays identical.
  setParagraphDirection(dir) {
    if (dir !== 'ltr' && dir !== 'rtl' && dir !== null) return;
    const index = this.activeIndex;
    this.paragraphs[index] = withDir(this.paragraphs[index], dir);
    this._commit("direction-override");
    this.focusOffset(index, this.focus.offset);
  }

  undo() {
    if (this.undoStack.length < 2) return;
    this.redoStack.push(this.undoStack.pop());
    const snapshot = this.undoStack[this.undoStack.length - 1];
    this._restore(snapshot);
  }

  redo() {
    const snapshot = this.redoStack.pop();
    if (!snapshot) return;
    this.undoStack.push(snapshot);
    this._restore(snapshot);
  }

  _onPaste(event) {
    event.preventDefault();
    const selection = this._logicalSelection();
    if (!selection) return;
    const structured = event.clipboardData.getData(MIME);
    let incoming;
    if (structured) {
    // Round-trip from this editor: parse and normalize, never trust the
    // clipboard object to be clean or immutable.
	  try {
		incoming = parseClipboardPayload(JSON.parse(structured));
	  } catch {
		incoming = parseClipboardPayload(event.clipboardData.getData('text/plain'));
	  }
    } else {
    incoming = parseClipboardPayload(event.clipboardData.getData('text/plain'));
    }
    this._insertText(selection, incoming.text);
    this._commit();
  }

  _onCopy(event) {
    const selection = this._logicalSelection();
    if (!selection) return;
    event.preventDefault();
    const { start, end } = this._selectionBounds(selection);
    const paragraph = this.paragraphs[selection.paragraph];
    // Plain text is clean logical order with zero bidi control characters,
    // so pasting it elsewhere (or back here) cannot accumulate isolates.
    const plain = normalizePastedText([...paragraph.text].slice(start, end).join(''));
    event.clipboardData.setData('text/plain', plain);
    event.clipboardData.setData(MIME, JSON.stringify({
      text: plain,
      dir: effectiveDir(paragraph),
    }));
    if (event.type === 'cut') {
      this.paragraphs[selection.paragraph] = withText(
        paragraph,
        paragraph.text.slice(0, start) + paragraph.text.slice(end),
      );
      this.anchor = this.focus = { paragraph: selection.paragraph, offset: start };
      this._commit();
    }
  }

  // Replace all content with server-provided fixture paragraphs. The editor
  // clones every record so later edits cannot mutate the fetched objects.
  loadParagraphs(records) {
    this.paragraphs = records.map((record) => createParagraph(
    normalizePastedText(String(record.text ?? '')),
    record.dir === 'ltr' || record.dir === 'rtl' ? record.dir : null,
    ));
    this.activeIndex = 0;
    this.anchor = this.focus = { paragraph: 0, offset: 0 };
    this.undoStack = [this._snapshot('load-baseline')];
    this.redoStack = [];
    this._render();
  }

  // Exposed for tests and the toolbar.
  getModel() {
    return {
    paragraphs: this.paragraphs.map((p) => ({ ...p })),
    controlCount: this.paragraphs.reduce((sum, p) => sum + countBidiControls(p.text), 0),
    };
  }

  // Public editing entry points used by tests and future UI surfaces. Each
  // one records an undo snapshot first, exactly like the input event path.
  editInsertText(text, offset = this.focus.offset, paragraphIndex = this.activeIndex) {
    const clean = normalizePastedText(String(text));
    const selection = {
    paragraph: paragraphIndex,
    anchor: offset,
    focus: offset,
    collapsed: true,
    };
    this._insertText(selection, clean);
    this._commit();
  }

  editPasteText(text, offset = this.focus.offset, paragraphIndex = this.activeIndex) {
    const parsed = parseClipboardPayload(text);
    const selection = {
    paragraph: paragraphIndex,
    anchor: offset,
    focus: offset,
    collapsed: true,
    };
    this._insertText(selection, parsed.text);
    this._commit();
  }

  replaceAll(paragraphs) {
    const records = paragraphs.map((p) => ({ ...p }));
    this.paragraphs = records.map((record) => createParagraph(
    normalizePastedText(String(record.text ?? '')),
    record.dir === 'ltr' || record.dir === 'rtl' ? record.dir : null,
    ));
    this.activeIndex = 0;
    this.anchor = this.focus = { paragraph: 0, offset: 0 };
    this.undoStack = [this._snapshot('baseline')];
    this.redoStack = [];
    this._render();
  }
}
