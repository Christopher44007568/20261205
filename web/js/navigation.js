// 页码恢复保护。
// 规则：用户在本会话中手动选择过新页面后，恢复动作不得覆盖该选择；
// 只有在“尚未发生手动导航”时，保存的上次页才允许被恢复。

export function createNavigationGuard(initialPage) {
  let currentPage = initialPage;
  let userNavigated = false;

  return {
    get page() {
      return currentPage;
    },
    get hasUserNavigated() {
      return userNavigated;
    },
    // 用户通过键盘、按钮等主动翻页时调用。
    userSelect(page) {
      currentPage = page;
      userNavigated = true;
      return currentPage;
    },
    // 系统侧更新（例如初次渲染、外部数据回填），不标记为用户选择。
    systemSync(page) {
      currentPage = page;
      return currentPage;
    },
    // 返回 { restored, page }；被保护拦截时 restored=false 且页码不变。
    restore(savedPage) {
      if (userNavigated || savedPage === null || savedPage === undefined) {
        return { restored: false, page: currentPage };
      }
      currentPage = savedPage;
      return { restored: true, page: currentPage };
    },
  };
}
