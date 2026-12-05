// 全屏管理。
// 界面状态只有一个事实来源：fullscreenchange 事件。
// 无论是按钮退出、系统 Esc 还是权限变化，浏览器都会触发该事件，
// 因此三种来源天然在同一个回调里完成同步。

function pickFullscreenApi(doc, element) {
  if (element.requestFullscreen && doc.exitFullscreen && doc.fullscreenElement !== undefined) {
    return {
      request: () => element.requestFullscreen(),
      exit: () => doc.exitFullscreen(),
      element: () => doc.fullscreenElement,
      changeEvent: 'fullscreenchange',
      errorEvent: 'fullscreenerror',
    };
  }
  if (element.webkitRequestFullscreen && doc.webkitExitFullscreen) {
    return {
      request: () => element.webkitRequestFullscreen(),
      exit: () => doc.webkitExitFullscreen(),
      element: () => doc.webkitFullscreenElement,
      changeEvent: 'webkitfullscreenchange',
      errorEvent: 'webkitfullscreenerror',
    };
  }
  return null;
}

export function createFullscreenManager(doc, onChange, onError) {
  const element = doc.documentElement;
  const api = pickFullscreenApi(doc, element);
  let listenersBound = false;

  function isSupported() {
    return api !== null;
  }

  function isActive() {
    return api ? api.element() !== null : false;
  }

  function handleChange() {
    onChange(isActive());
  }

  function handleError(event) {
    if (typeof onError === 'function') onError(event);
  }

  function ensureListeners() {
    if (!api || listenersBound) return;
    doc.addEventListener(api.changeEvent, handleChange);
    doc.addEventListener(api.errorEvent, handleError);
    listenersBound = true;
  }

  async function enter() {
    if (!api) {
      const error = new Error('当前浏览器不支持 Fullscreen API');
      error.code = 'UNSUPPORTED';
      throw error;
    }
    ensureListeners();
    if (isActive()) return;
    try {
      await api.request();
    } catch (error) {
      // 用户拒绝授权会以 rejection 形式到达；状态同步仍交给
      // fullscreenchange（拒绝时不会进入全屏，事件会保持非全屏）。
      error.code = error.code || 'PERMISSION_DENIED';
      throw error;
    }
  }

  async function exit() {
    if (!api || !isActive()) return;
    await api.exit();
  }

  function destroy() {
    if (!api || !listenersBound) return;
    doc.removeEventListener(api.changeEvent, handleChange);
    doc.removeEventListener(api.errorEvent, handleError);
    listenersBound = false;
  }

  ensureListeners();

  return { enter, exit, isActive, isSupported, destroy };
}
