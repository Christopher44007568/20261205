// Renders one document into a scroll pane and keeps block DOM nodes addressable
// by id so jumps and highlights never miss.

export function renderDocument(container, doc, collapsedIds, handlers) {
  container.innerHTML = "";
  const collapsed = new Set(collapsedIds || []);
  const hidden = collectHidden(doc, collapsed);

  for (const block of flatten(doc)) {
    if (hidden.has(block.id)) continue;
    container.appendChild(renderBlock(block, collapsed, handlers));
  }
}

function collectHidden(doc, collapsed) {
  const hidden = new Set();
  const walk = (blocks, ancestors) => {
    for (const block of blocks) {
      if (ancestors.some((id) => collapsed.has(id))) hidden.add(block.id);
      if (block.children) walk(block.children, [...ancestors, block.id]);
    }
  };
  walk(doc.blocks, []);
  for (const id of collapsed) {
    if (!isChapter(doc, id)) hidden.add(id);
  }
  return hidden;
}

function isChapter(doc, id) {
  return flatten(doc).some((block) => block.id === id && block.kind === "chapter");
}

export function flatten(doc) {
  const out = [];
  const walk = (blocks) => {
    for (const block of blocks) {
      out.push(block);
      if (block.children) walk(block.children);
    }
  };
  walk(doc.blocks);
  return out;
}

function renderBlock(block, collapsed, handlers) {
  const element = document.createElement("article");
  element.className = `block ${block.kind}`;
  element.dataset.blockId = block.id;
  element.dataset.kind = block.kind;

  const body = document.createElement("div");
  body.textContent = block.kind === "chapter" ? block.title : block.text;
  element.appendChild(body);

  const meta = document.createElement("span");
  meta.className = "meta";
  meta.textContent = `${block.id} · ${block.kind}${block.chapter ? " · " + block.chapter : ""}`;
  element.appendChild(meta);

  const actions = document.createElement("div");
  actions.className = "actions";
  const collapseButton = document.createElement("button");
  collapseButton.type = "button";
  collapseButton.textContent = collapsed.has(block.id) ? "展开" : "折叠";
  collapseButton.addEventListener("click", () =>
    handlers.onToggleCollapse(block.id, !collapsed.has(block.id)));
  actions.appendChild(collapseButton);

  if (block.kind === "footnote") {
    const jumpButton = document.createElement("button");
    jumpButton.type = "button";
    jumpButton.textContent = "脚注跳转";
    jumpButton.addEventListener("click", () => handlers.onFootnote(block.id));
    actions.appendChild(jumpButton);
  } else {
    const jumpButton = document.createElement("button");
    jumpButton.type = "button";
    jumpButton.textContent = "跳转并联动";
    jumpButton.addEventListener("click", () => handlers.onJump(block.id));
    actions.appendChild(jumpButton);
  }
  element.appendChild(actions);

  if (collapsed.has(block.id)) element.classList.add("collapsed");
  return element;
}

export function clearMarks(container) {
  for (const element of container.querySelectorAll(".highlight,.jump-target,.fallback-target")) {
    element.classList.remove("highlight", "jump-target", "fallback-target");
  }
}

export function markBlock(container, blockId, markClass) {
  const element = container.querySelector(`[data-block-id="${CSS.escape(blockId)}"]`);
  if (element) element.classList.add(markClass);
  return element;
}

export function highlightHits(container, hits) {
  clearMarks(container);
  for (const hit of hits) {
    markBlock(container, hit.blockId, "highlight");
  }
}

export function scrollToBlock(container, blockId) {
  const element = container.querySelector(`[data-block-id="${CSS.escape(blockId)}"]`);
  if (element) {
    element.scrollIntoView({ behavior: "smooth", block: "start" });
  }
  return element;
}
