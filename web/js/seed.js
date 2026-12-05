// 受控样例数据与列表 DOM 渲染。所有稳定钩子（id / data-* / ARIA）在此生成。

export const SEED_ITEMS = [
  {
    id: 'task-1', title: '梳理指针协商状态机', tag: '交互核心',
    meta: '阈值 8px · 长按 420ms · 候选链由内向外',
    slides: [
      { label: '候选链', color: 'linear-gradient(135deg,#2563eb,#0ea5e9)' },
      { label: '移动阈值', color: 'linear-gradient(135deg,#7c3aed,#a855f7)' },
      { label: '方向仲裁', color: 'linear-gradient(135deg,#0f766e,#14b8a6)' },
      { label: '捕获协商', color: 'linear-gradient(135deg,#b45309,#f59e0b)' },
    ],
  },
  {
    id: 'task-2', title: '嵌套轮播横向手势', tag: '横向滑动',
    meta: '卡片内轮播与外层纵滚按主导轴分流',
    slides: [
      { label: '轮播 A', color: 'linear-gradient(135deg,#be123c,#f43f5e)' },
      { label: '轮播 B', color: 'linear-gradient(135deg,#1d4ed8,#3b82f6)' },
      { label: '轮播 C', color: 'linear-gradient(135deg,#15803d,#22c55e)' },
      { label: '轮播 D', color: 'linear-gradient(135deg,#a16207,#eab308)' },
    ],
  },
  {
    id: 'task-3', title: '长按拖拽排序与占位', tag: '长按拖拽',
    meta: '按住热区 420ms 武装，越阈后拖拽接管',
    slides: [
      { label: '拾起', color: 'linear-gradient(135deg,#6d28d9,#8b5cf6)' },
      { label: '占位符', color: 'linear-gradient(135deg,#0e7490,#06b6d4)' },
      { label: '落点计算', color: 'linear-gradient(135deg,#9d174d,#ec4899)' },
      { label: '提交顺序', color: 'linear-gradient(135deg,#166534,#4ade80)' },
    ],
  },
  {
    id: 'task-4', title: '取消与系统抢占恢复', tag: '状态恢复',
    meta: 'pointercancel / blur / Esc 回滚顺序与滚动',
    slides: [
      { label: 'pointercancel', color: 'linear-gradient(135deg,#991b1b,#ef4444)' },
      { label: '窗口失焦', color: 'linear-gradient(135deg,#334155,#64748b)' },
      { label: '可见性变化', color: 'linear-gradient(135deg,#1e40af,#60a5fa)' },
      { label: '快照还原', color: 'linear-gradient(135deg,#065f46,#34d399)' },
    ],
  },
  {
    id: 'task-5', title: '键盘等价操作矩阵', tag: '无障碍',
    meta: '空格拾起 · 方向键移动 · Enter 放下 · Esc 取消',
    slides: [
      { label: 'Tab 焦点', color: 'linear-gradient(135deg,#0369a1,#38bdf8)' },
      { label: '方向键', color: 'linear-gradient(135deg,#7c2d12,#fb923c)' },
      { label: '按钮等价', color: 'linear-gradient(135deg,#4d7c0f,#84cc16)' },
      { label: 'ARIA 播报', color: 'linear-gradient(135deg,#86198f,#d946ef)' },
    ],
  },
  {
    id: 'task-6', title: '代理重试与回包代际门', tag: 'Go 代理',
    meta: '本机故障上游 + 3 次尝试；关闭后回包丢弃',
    slides: [
      { label: '注入 503', color: 'linear-gradient(135deg,#b91c1c,#f87171)' },
      { label: '退避重试', color: 'linear-gradient(135deg,#1e3a8a,#818cf8)' },
      { label: '代际门', color: 'linear-gradient(135deg,#115e59,#2dd4bf)' },
      { label: '忽略迟到包', color: 'linear-gradient(135deg,#713f12,#facc15)' },
    ],
  },
];

function el(tag, className, html) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (html !== undefined) node.innerHTML = html;
  return node;
}

// renderItems 把种子数据渲染为稳定的列表项 + 嵌套轮播。
export function renderItems(listEl) {
  listEl.innerHTML = '';
  for (const item of SEED_ITEMS) {
    const index = SEED_ITEMS.indexOf(item) + 1;
    const li = el('li', 'drag-item');
    li.dataset.dragItem = item.id;
    li.dataset.id = item.id;
    li.tabIndex = 0;
    li.setAttribute('role', 'listitem');
    li.setAttribute('aria-roledescription', '可长按拖拽排序的任务项');
    li.setAttribute('aria-grabbed', 'false');
    li.setAttribute('aria-keyshortcuts', 'Space Enter ArrowUp ArrowDown Home End Escape Alt+ArrowUp Alt+ArrowDown');
    li.setAttribute('aria-label', `${item.title}，${item.meta}。按空格或回车拾起后可用方向键排序。`);

    const handle = el('button', 'drag-handle', '⠿');
    handle.type = 'button';
    handle.dataset.dragHandle = '';
    handle.setAttribute('aria-label', `${item.title} 拖拽手柄：按住拖动排序；也可聚焦条目后按空格`);
    handle.title = '按住拖动 / 长按条目拖拽';

    const main = el('div', 'item-main');
    const head = el('div', 'item-head', '');
    head.dataset.dragSurface = '';
    head.appendChild(el('div', 'item-title', item.title));
    const meta = el('div', 'item-meta', '');
    meta.appendChild(el('span', 'item-tag', item.tag));
    meta.appendChild(document.createTextNode(`任务 ${index} · ${item.meta}`));
    head.appendChild(meta);

    const carousel = buildCarousel(item, index);
    main.appendChild(head);
    main.appendChild(carousel);

    const actions = el('div', 'item-actions');
    actions.dataset.gestureIgnore = '';
    const up = el('button', 'mini-btn', '↑ 上移');
    up.type = 'button';
    up.dataset.moveUp = item.id;
    up.setAttribute('aria-label', `将 ${item.title} 上移一位`);
    const down = el('button', 'mini-btn', '↓ 下移');
    down.type = 'button';
    down.dataset.moveDown = item.id;
    down.setAttribute('aria-label', `将 ${item.title} 下移一位`);
    actions.append(up, down);

    li.append(handle, main, actions);
    listEl.appendChild(li);
  }
  wireCarouselControls(listEl);
  return SEED_ITEMS.map((item) => item.id);
}

function buildCarousel(item, itemIndex) {
  const root = el('div', 'h-carousel');
  const track = el('div', 'h-carousel-track');
  track.dataset.gestureRegion = 'h-carousel';
  track.dataset.regionId = `h-carousel-${itemIndex}`;
  track.dataset.carouselTrack = '';
  track.tabIndex = 0;
  track.setAttribute('role', 'region');
  track.setAttribute('aria-label', `${item.title} 的嵌套横向轮播，左右方向键滑动`);
  item.slides.forEach((slide, slideIndex) => {
    const card = el('div', 'h-slide');
    card.style.background = slide.color;
    card.style.flexBasis = '168px';
    card.dataset.slide = `${item.id}-${slideIndex + 1}`;
    card.setAttribute('aria-hidden', 'false');
    card.appendChild(el('span', '', `${slide.label} ${slideIndex + 1}`));
    track.appendChild(card);
  });
  const controls = el('div', 'carousel-controls');
  // 每轮播 6 张固定宽度幻灯片，保证桌面与窄屏都有可滑动溢出。
  while (track.querySelectorAll('.h-slide').length < 6) {
    const extraIndex = track.querySelectorAll('.h-slide').length + 1;
    const card = el('div', 'h-slide');
    card.style.background = `linear-gradient(135deg, hsl(${(itemIndex * 47 + extraIndex * 31) % 360} 62% 45%), hsl(${(itemIndex * 47 + extraIndex * 31 + 40) % 360} 70% 58%))`;
    card.style.flexBasis = '168px';
    card.dataset.slide = `${item.id}-extra-${extraIndex}`;
    card.appendChild(el('span', '', `扩展卡片 ${extraIndex}`));
    track.appendChild(card);
  }
  const totalSlides = track.querySelectorAll('.h-slide').length;
  const prev = el('button', 'carousel-arrow', '‹');
  prev.type = 'button';
  prev.dataset.carouselPrev = `${itemIndex}`;
  prev.setAttribute('aria-label', `轮播 ${itemIndex} 上一张`);
  const indicator = el('span', 'carousel-index', `1/${item.slides.length}`);
  indicator.dataset.carouselIndex = itemIndex;
  const next = el('button', 'carousel-arrow', '›');
  next.type = 'button';
  next.dataset.carouselNext = `${itemIndex}`;
  next.setAttribute('aria-label', `轮播 ${itemIndex} 下一张`);
  controls.append(prev, indicator, next);
  root.append(track, controls);
  return root;
}

// 轮播按钮与指示条（鼠标等价操作）；指针拖拽由协调器统一处理。
export function wireCarouselControls(scope = document) {
  scope.querySelectorAll('.h-carousel').forEach((root) => {
    if (root.dataset.wired === '1') return;
    root.dataset.wired = '1';
    const track = root.querySelector('[data-carousel-track]');
    const indexLabel = root.querySelector('[data-carousel-index]');
    const slides = [...track.querySelectorAll('.h-slide')];
    const prev = root.querySelector('[data-carousel-prev]');
    const next = root.querySelector('[data-carousel-next]');

    const step = () => {
      const first = slides[0].getBoundingClientRect();
      const gap = parseFloat(getComputedStyle(track).columnGap || '8') || 8;
      return first.width + gap;
    };
    const refresh = () => {
      const maxScroll = track.scrollWidth - track.clientWidth;
      const position = track.scrollLeft;
      let current = 1;
      let best = Infinity;
      slides.forEach((slide, i) => {
        const distance = Math.abs(slide.offsetLeft - track.scrollLeft);
        if (distance < best) { best = distance; current = i + 1; }
      });
      indexLabel.textContent = `${current}/${slides.length}`;
      prev.disabled = track.scrollLeft <= 2;
      next.disabled = track.scrollLeft >= maxScroll - 2;
    };
    prev.addEventListener('click', () => track.scrollBy({ left: -step(), behavior: 'smooth' }));
    next.addEventListener('click', () => track.scrollBy({ left: step(), behavior: 'smooth' }));
    track.addEventListener('scroll', refresh, { passive: true });
    requestAnimationFrame(refresh);
    refresh();
  });
}

export function scrollCarouselTo(track, direction) {
  const slides = [...track.querySelectorAll('.h-slide')];
  if (!slides.length) return;
  const first = slides[0].getBoundingClientRect();
  const gap = parseFloat(getComputedStyle(track).columnGap || '8') || 8;
  const stepPx = first.width + gap;
  if (direction === 'start') track.scrollTo({ left: 0, behavior: 'smooth' });
  else if (direction === 'end') track.scrollTo({ left: track.scrollWidth, behavior: 'smooth' });
  else track.scrollBy({ left: direction * stepPx, behavior: 'smooth' });
}
