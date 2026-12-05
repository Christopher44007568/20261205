// Shared version constants for the Nested Return Path Animator (NRPA).
// Must stay in sync with internal/nrpa/version.go on the Go side.
export const NRPA_VERSION = Object.freeze({
  service: 'nested-return-path-animator',
  animator: '嵌套返回路径动画器',
  animatorVersion: '1.0.0',
  serviceVersion: '1.0.0',
  apiVersion: 'nrpa/v1',
  responseVersion: 'nrpa-response/1',
});

export const EVENT_META = Object.freeze({
  open: { label: '打开', verb: '打开弹层', color: 'open' },
  switch: { label: '切页', verb: '切换页面', color: 'switch' },
  close: { label: '关闭', verb: '关闭弹层', color: 'close' },
  cancel: { label: '取消', verb: '取消弹层', color: 'cancel' },
});

export const BRANCH_META = Object.freeze({
  'source-mark': { label: '焦点来源标记', phase: 'source' },
  'target-link': { label: '返回路径连线', phase: 'link' },
  'ancestor-check': { label: '失效点与最近祖先校验', phase: 'ancestor' },
});

export function branchLabel(id) {
  return BRANCH_META[id]?.label || id;
}
