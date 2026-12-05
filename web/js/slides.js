export const SLIDES = [
  {
    title: '开场：浏览器内演示控制器',
    bullets: ['全屏演示', '演讲提示', '计时与页码恢复'],
    notes: '开场先说明三个核心能力，强调所有控制都在浏览器内完成，无需插件。',
  },
  {
    title: '全屏的三种退出来源',
    bullets: ['点击退出按钮', '按下系统 Esc', '权限变化导致退出'],
    notes: '强调界面只有一个事实来源：fullscreenchange 事件，三种来源都会同步按钮与状态。',
  },
  {
    title: '键盘导航始终可用',
    bullets: ['方向键 / 空格翻页', 'Home、End 跳转首尾页', 'N 切换提示，F 切换全屏'],
    notes: '即使用户拒绝全屏权限，键盘导航和演讲提示仍然在普通模式下完全可用。',
  },
  {
    title: '计时与全屏相互独立',
    bullets: ['暂停只冻结计时', '全屏切换不影响计时', '两类状态分开持久化'],
    notes: '演示时可以先暂停计时再进入全屏，恢复后计时从暂停处继续。',
  },
  {
    title: '恢复上次页与接口桩',
    bullets: ['自动恢复上次页', '手动选择的新页面不被覆盖', 'Go 接口桩：成功 / 离线 / 超时'],
    notes: '收尾演示恢复按钮的保护逻辑，以及接口桩三态下结果区如何分步重试。',
  },
];

export function clampPage(page, total = SLIDES.length) {
  if (!Number.isFinite(page)) return 1;
  return Math.min(total, Math.max(1, Math.round(page)));
}

export function nextPage(page, total = SLIDES.length) {
  return clampPage(page + 1, total);
}

export function prevPage(page, total = SLIDES.length) {
  return clampPage(page - 1, total);
}
