// 键盘与鼠标替代操作：
// - 列表条目：roving tabindex，↑/↓ 移动焦点，空格/回车拾起键盘拖拽，
//   拖拽中 ↑/↓/Home/End 排序，Enter/空格放下，Esc 恢复，Alt+↑/↓ 直接换位。
// - 横向轮播 / 标签条：方向键与 Home/End；按钮提供鼠标等价操作。
// - 纵向滚动区：方向键 / PageUp / PageDown / Home / End。

export function installKeyboard(stage, actions) {
  stage.addEventListener('keydown', (event) => {
    if (event.defaultPrevented) return;
    const key = event.key;
    const target = event.target;

    // 1) 键盘拖拽进行中：列表条目上的按键全部用于排序/提交/取消。
    if (actions.keyboardDragActive()) {
      const draggingItem = target.closest?.('[data-drag-item]');
      if (draggingItem) {
        if (key === 'ArrowUp') { event.preventDefault(); actions.kbdMove(-1); return; }
        if (key === 'ArrowDown') { event.preventDefault(); actions.kbdMove(1); return; }
        if (key === 'Home') { event.preventDefault(); actions.kbdJump(0); return; }
        if (key === 'End') { event.preventDefault(); actions.kbdJump('end'); return; }
        if (key === 'Enter' || key === ' ' || key === 'Spacebar') { event.preventDefault(); actions.kbdCommit(); return; }
        if (key === 'Escape') { event.preventDefault(); actions.kbdCancel(); return; }
      }
    }

    const item = target.closest?.('[data-drag-item]');

    // 2) Alt + 方向键：无需拾起即可直接换位（鼠标拖拽的等价快捷操作）。
    if (event.altKey && item && (key === 'ArrowUp' || key === 'ArrowDown')) {
      event.preventDefault();
      actions.moveItemImmediate(item.dataset.id, key === 'ArrowUp' ? -1 : 1);
      return;
    }

    // 3) 焦点在条目本身：方向键移动 roving 焦点，空格/回车拾起。
    if (item && target === item) {
      if (key === 'ArrowUp') { event.preventDefault(); actions.focusNeighborItem(item, -1); return; }
      if (key === 'ArrowDown') { event.preventDefault(); actions.focusNeighborItem(item, 1); return; }
      if (key === 'Home') { event.preventDefault(); actions.focusItemIndex(0); return; }
      if (key === 'End') { event.preventDefault(); actions.focusItemIndex(actions.itemCount() - 1); return; }
      if (key === ' ' || key === 'Enter' || key === 'Spacebar') {
        event.preventDefault();
        actions.kbdBegin(item);
        return;
      }
    }

    // 4) 嵌套横向轮播轨道。
    const carouselTrack = target.closest?.('[data-gesture-region="h-carousel"]');
    if (carouselTrack && target === carouselTrack
        && (key === 'ArrowLeft' || key === 'ArrowRight' || key === 'Home' || key === 'End')) {
      event.preventDefault();
      actions.carouselKey(carouselTrack, key);
      return;
    }

    // 5) 顶部横向标签条（roving tab）。
    const tabStrip = target.closest?.('#tab-strip');
    if (tabStrip && target.classList?.contains('tab')
        && (key === 'ArrowLeft' || key === 'ArrowRight' || key === 'Home' || key === 'End')) {
      event.preventDefault();
      actions.tabKey(target, key);
      return;
    }

    // 6) 纵向滚动区自身获得焦点时的滚动键。
    const scroller = target.closest?.('#vertical-scroller');
    if (scroller && target === scroller
        && ['ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End', ' '].includes(key)) {
      event.preventDefault();
      actions.scrollerKey(key);
    }
  });
}
