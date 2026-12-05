/*!
 * orientation-core.js — 本地演示页专用的屏幕方向适配器核心
 *
 * 纯逻辑模块（无 DOM 依赖），浏览器中挂到 window.OrientationCore，
 * Node 中可直接 require 进行可重复验证。分类规则与 Go 端
 * internal/orientation/classify.go 保持一一对应；受控样例的 expected
 * 由 Go 控制器返回，页面回放时会用本模块本地复算并交叉校验。
 */
(function (root, factory) {
  var api = factory();
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
  if (root) {
    root.OrientationCore = api;
  }
})(typeof self !== 'undefined' ? self : (typeof globalThis !== 'undefined' ? globalThis : this), function () {
  'use strict';

  var DIRECTION = { PORTRAIT: 'portrait', LANDSCAPE: 'landscape' };
  var SOURCE = { API: 'orientation-api', SIZE_FALLBACK: 'size-fallback' };
  var REASON = {
    API_UNSUPPORTED: 'api-unsupported',
    LOCKED: 'rotation-locked',
    SIZE_CHANGE: 'size-change'
  };
  var LAYOUT = { PORTRAIT_STACK: 'portrait-stack', LANDSCAPE_SPLIT: 'landscape-split' };
  var TRANSITION_MS = 420;

  function orientationTypeDirection(type) {
    if (typeof type !== 'string' || !type) return null;
    if (type.indexOf('portrait') === 0) return DIRECTION.PORTRAIT;
    if (type.indexOf('landscape') === 0) return DIRECTION.LANDSCAPE;
    return null;
  }

  function directionFromSize(viewport) {
    var vp = viewport || {};
    var width = Number(vp.width) || 0;
    var height = Number(vp.height) || 0;
    return width > height ? DIRECTION.LANDSCAPE : DIRECTION.PORTRAIT;
  }

  function sourceLabel(source, reason) {
    if (source === SOURCE.API) {
      return '方向来源：Screen Orientation API（screen.orientation）';
    }
    if (reason === REASON.API_UNSUPPORTED) {
      return '方向来源：尺寸变化候选（浏览器不支持方向 API）';
    }
    if (reason === REASON.LOCKED) {
      return '方向来源：尺寸变化候选（系统旋转锁定，API 方向不可信）';
    }
    return '方向来源：尺寸变化候选（resize / 视口尺寸）';
  }

  // classifyObservation mirrors orientation.Classify in Go.
  function classifyObservation(obs) {
    obs = obs || {};
    var vp = obs.viewport || {};
    var sizeDirection = directionFromSize(vp);
    var orientation = obs.orientation || {};
    var type = typeof orientation.type === 'string' ? orientation.type : '';
    var angle = Number(orientation.angle) || 0;
    var apiDirection = orientationTypeDirection(type);

    var direction;
    var source;
    var reason = '';
    var basis;

    if (obs.apiSupported && !obs.locked && apiDirection) {
      direction = apiDirection;
      source = SOURCE.API;
      basis = 'screen.orientation.type=' + type + ' angle=' + angle;
    } else if (!obs.apiSupported) {
      direction = sizeDirection;
      source = SOURCE.SIZE_FALLBACK;
      reason = REASON.API_UNSUPPORTED;
      basis = '视口 ' + vp.width + 'x' + vp.height + '；方向 API 不可用';
    } else if (obs.locked) {
      direction = sizeDirection;
      source = SOURCE.SIZE_FALLBACK;
      reason = REASON.LOCKED;
      basis = '系统旋转锁定；忽略 API 报告的 ' + type +
        '，改用视口 ' + vp.width + 'x' + vp.height;
    } else {
      direction = sizeDirection;
      source = SOURCE.SIZE_FALLBACK;
      reason = REASON.SIZE_CHANGE;
      basis = '方向 API 无有效类型，改用视口 ' + vp.width + 'x' + vp.height;
    }

    var mode = direction === DIRECTION.LANDSCAPE ? LAYOUT.LANDSCAPE_SPLIT : LAYOUT.PORTRAIT_STACK;
    return {
      direction: direction,
      source: source,
      sourceReason: reason,
      sourceLabel: sourceLabel(source, reason),
      basis: basis,
      layoutMode: mode,
      arrangement: mode === LAYOUT.LANDSCAPE_SPLIT
        ? 'controls-description-side-canvas-main'
        : 'controls-top-canvas-middle-description-bottom',
      remeasure: true,
      remeasureTrigger: obs.sizeChanged ? 'size-change' : 'orientation'
    };
  }

  // validateObservation mirrors orientation.ValidateObservation and records
  // the code location for the audit log / UI error panel.
  function validateObservation(obs) {
    obs = obs || {};
    var vp = obs.viewport || {};
    var width = Number(vp.width) || 0;
    var height = Number(vp.height) || 0;
    if (width <= 0 || height <= 0) {
      return {
        code: 'INVALID_VIEWPORT', field: 'viewport.width/height',
        stage: 'validate-observation',
        message: '视口尺寸必须为正数，收到 ' + width + 'x' + height,
        location: 'web/orientation-core.js:validateObservation'
      };
    }
    if (width > 20000 || height > 20000) {
      return {
        code: 'VIEWPORT_TOO_LARGE', field: 'viewport',
        stage: 'validate-observation',
        message: '视口尺寸超出受控范围（<=20000），收到 ' + width + 'x' + height,
        location: 'web/orientation-core.js:validateObservation'
      };
    }
    if (obs.apiSupported && obs.orientation && obs.orientation.type &&
        !orientationTypeDirection(obs.orientation.type)) {
      return {
        code: 'UNKNOWN_ORIENTATION_TYPE', field: 'orientation.type',
        stage: 'validate-observation',
        message: '无法识别的 orientation.type: ' + obs.orientation.type,
        location: 'web/orientation-core.js:validateObservation'
      };
    }
    return null;
  }

  // canvasMetrics derives backing-store size from FRESH CSS measurements.
  function canvasMetrics(cssWidth, cssHeight, dpr) {
    var ratio = Math.max(1, Number(dpr) || 1);
    var cssW = Math.max(0, Number(cssWidth) || 0);
    var cssH = Math.max(0, Number(cssHeight) || 0);
    return {
      cssWidth: cssW,
      cssHeight: cssH,
      dpr: ratio,
      backingWidth: Math.round(cssW * ratio),
      backingHeight: Math.round(cssH * ratio)
    };
  }

  // mapPointerToCanvas maps a pointer event to canvas coordinates using the
  // rect captured from getBoundingClientRect() AT EVENT TIME. Callers must not
  // pass a rect cached before the rotation / lock period.
  function mapPointerToCanvas(clientX, clientY, rect, metrics) {
    if (!rect || !metrics) return null;
    var rectWidth = rect.width || metrics.cssWidth || 1;
    var rectHeight = rect.height || metrics.cssHeight || 1;
    var x = (clientX - rect.left) * (metrics.cssWidth / rectWidth);
    var y = (clientY - rect.top) * (metrics.cssHeight / rectHeight);
    return {
      x: Math.round(x * 100) / 100,
      y: Math.round(y * 100) / 100,
      nx: metrics.cssWidth ? x / metrics.cssWidth : 0,
      ny: metrics.cssHeight ? y / metrics.cssHeight : 0
    };
  }

  // createAdapter owns the rotation transition lock and the preserved workflow
  // state (current step + input text). DOM access is injected via host hooks so
  // the state machine is unit-testable without a browser.
  function createAdapter(options) {
    options = options || {};
    var host = options.host || {};
    var delayFn = options.delayFn || function (ms) {
      return new Promise(function (resolve) { setTimeout(resolve, ms); });
    };

    var state = {
      busy: false,
      transitionSeq: 0,
      transitions: 0,
      droppedDuplicates: 0,
      direction: null,
      decision: null,
      measurement: null,
      step: 1,
      note: ''
    };

    function preserved() {
      return { step: state.step, note: state.note, noteLength: state.note.length };
    }

    function requestTransition(observation, callOptions) {
      callOptions = callOptions || {};
      if (state.busy) {
        state.droppedDuplicates++;
        if (typeof host.onDuplicateRejected === 'function') {
          host.onDuplicateRejected({ seq: state.transitionSeq, reason: 'rotation-busy' });
        }
        return Promise.resolve({ accepted: false, reason: 'rotation-busy', preserved: preserved() });
      }

      state.busy = true;
      state.transitionSeq++;
      var seq = state.transitionSeq;
      state.transitions++;
      if (typeof host.setBusy === 'function') host.setBusy(true, 'orientation-transition');

      var waitMs = callOptions.delayMs === undefined ? TRANSITION_MS : callOptions.delayMs;
      return Promise.resolve()
        .then(function () { return waitMs > 0 ? delayFn(waitMs) : null; })
        .then(function () {
          var decision = classifyObservation(observation);
          // Measurement happens after the transition window against live DOM;
          // stale coordinates from the locked/old orientation are never reused.
          var measurement = typeof host.measureLayout === 'function'
            ? host.measureLayout(decision) : null;
          state.measurement = measurement;
          state.decision = decision;
          state.direction = decision.direction;
          if (typeof host.applyLayout === 'function') host.applyLayout(decision, measurement, seq);
          if (typeof host.renderSource === 'function') host.renderSource(decision);
          if (typeof host.onSettled === 'function') {
            host.onSettled(decision, measurement, preserved(), seq);
          }
          return { accepted: true, decision: decision, measurement: measurement,
                   preserved: preserved(), seq: seq };
        })
        .then(function (result) {
          state.busy = false;
          if (typeof host.setBusy === 'function') host.setBusy(false, 'settled');
          return result;
        }, function (err) {
          state.busy = false;
          if (typeof host.setBusy === 'function') host.setBusy(false, 'error');
          throw err;
        });
    }

    function remeasure() {
      var measurement = typeof host.measureLayout === 'function'
        ? host.measureLayout(state.decision) : null;
      state.measurement = measurement;
      if (typeof host.applyMeasurement === 'function') host.applyMeasurement(measurement);
      return measurement;
    }

    return {
      state: state,
      requestTransition: requestTransition,
      remeasure: remeasure,
      setStep: function (step) { state.step = step; },
      setNote: function (note) { state.note = note == null ? '' : String(note); },
      getPreserved: preserved
    };
  }

  return {
    DIRECTION: DIRECTION,
    SOURCE: SOURCE,
    REASON: REASON,
    LAYOUT: LAYOUT,
    TRANSITION_MS: TRANSITION_MS,
    orientationTypeDirection: orientationTypeDirection,
    directionFromSize: directionFromSize,
    sourceLabel: sourceLabel,
    classifyObservation: classifyObservation,
    validateObservation: validateObservation,
    canvasMetrics: canvasMetrics,
    mapPointerToCanvas: mapPointerToCanvas,
    createAdapter: createAdapter
  };
});
