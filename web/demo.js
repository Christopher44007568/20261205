/* 演示页面接线：录制、回放、导入、弹层与危险提交确认。 */
"use strict";

const $ = (s) => document.querySelector(s);
const logEl = $("#log");
const statusEl = $("#status");
const stepsEl = $("#steps");

let recorder = null;
let replayer = null;
let recordedVersion = null;

function log(msg) {
  logEl.textContent += msg + "\n";
  logEl.scrollTop = logEl.scrollHeight;
}
function setStatus(s) { statusEl.textContent = "状态：" + s; }

function renderSteps(steps) {
  stepsEl.innerHTML = "";
  for (const st of steps) {
    const li = document.createElement("li");
    li.textContent = `${st.id} [${st.type}] ${st.selector}` +
      (st.value ? ` = "${st.value}"` : "") +
      (st.keys ? ` keys=${st.keys.join("+")}` : "") +
      (st.popupState ? ` -> ${st.popupState}` : "") +
      (st.danger ? " (危险)" : "");
    stepsEl.appendChild(li);
  }
}

/* 演示弹层与快捷键行为 */
const dialog = $("#help-dialog");
$("#btn-help").addEventListener("click", () => dialog.showModal());
$("#btn-close-dialog").addEventListener("click", () => dialog.close());
document.addEventListener("keydown", (e) => {
  if (e.altKey && (e.key === "h" || e.key === "H")) {
    e.preventDefault();
    dialog.open ? dialog.close() : dialog.showModal();
  }
});
$("#demo-form").addEventListener("submit", (e) => {
  e.preventDefault();
  log("表单已真实提交");
});

/* 录制 */
$("#btn-record").addEventListener("click", async () => {
  const res = await fetch("/api/orchestrator/actions");
  recordedVersion = (await res.json()).version;
  recorder = new KB.Recorder(() => renderSteps(recorder.steps));
  recorder.start();
  $("#btn-record").disabled = true;
  $("#btn-stop-record").disabled = false;
  setStatus("录制中（基于版本 " + recordedVersion + "）");
});
$("#btn-stop-record").addEventListener("click", () => {
  recorder.stop();
  $("#btn-record").disabled = false;
  $("#btn-stop-record").disabled = true;
  setStatus("录制结束，共 " + recorder.steps.length + " 步");
});

/* 回放 */
$("#btn-replay").addEventListener("click", async () => {
  if (!recorder || !recorder.steps.length) { log("没有可回放的步骤"); return; }
  replayer = new KB.Replayer(recorder.steps, {
    onLog: log,
    onPause: () => { setStatus("已暂停：等待重新绑定元素");
      document.body.classList.add("rebinding"); },
    onResume: () => { setStatus("回放中");
      document.body.classList.remove("rebinding"); },
    onDone: (done) => { setStatus(done ? "回放完成" : "回放已取消");
      $("#btn-cancel-replay").disabled = true;
      renderSteps(recorder.steps); },
    onVersionMismatch: (a, b) =>
      Promise.resolve(confirm(`录制版本 ${a} 与当前版本 ${b} 不一致，仍要回放吗？`)),
    confirmDanger: (step) =>
      Promise.resolve(confirm(`步骤 ${step.id} 是危险提交，确认执行吗？`)),
  });
  replayer.version = recordedVersion;
  $("#btn-cancel-replay").disabled = false;
  setStatus("回放中");
  try { await replayer.play(); }
  catch (err) { log(String(err)); setStatus("回放中止"); }
});
$("#btn-cancel-replay").addEventListener("click", () => {
  if (replayer) replayer.cancel();
  document.body.classList.remove("rebinding");
  $("#btn-cancel-replay").disabled = true;
  setStatus("回放已取消");
});

/* 加载服务端当前版本 */
$("#btn-load-server").addEventListener("click", async () => {
  const res = await fetch("/api/orchestrator/actions");
  const data = await res.json();
  recorder = new KB.Recorder(() => {});
  recorder.steps = data.steps;
  recordedVersion = data.version;
  renderSteps(data.steps);
  log("已加载服务端版本 " + data.version);
});

/* 导入旧数据：检查点冲突时先核对 */
$("#btn-import").addEventListener("click", async () => {
  const old = await (await fetch("/api/orchestrator/actions?version=v1")).json();
  const result = await KB.importActions(old, (info) =>
    Promise.resolve(confirm(
      `旧数据检查点与当前版本 ${info.currentVersion} 冲突，核对后仍要导入吗？`)));
  log("导入结果：" + JSON.stringify(result.detail));
});
