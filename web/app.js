// Demo SPA interactions. The debugger is loaded separately and never changes
// the application's own element selection logic.

const $ = (sel) => document.querySelector(sel);

function setVisible(el, visible) {
  el.hidden = !visible;
}

$('#menuBtn').addEventListener('click', (event) => {
  event.stopPropagation();
  setVisible($('#menu'), $('#menu').hidden);
});

$('#tipBtn').addEventListener('click', (event) => {
  event.stopPropagation();
  setVisible($('#tooltip'), $('#tooltip').hidden);
});

document.addEventListener('click', () => {
  setVisible($('#menu'), false);
  setVisible($('#tooltip'), false);
});

document.querySelectorAll('[data-open]').forEach((button) => {
  button.addEventListener('click', () => {
    const target = button.dataset.open;
    if (target === 'modal') setVisible($('#modalBackdrop'), true);
    if (target === 'drawer') setVisible($('#drawer'), true);
  });
});

document.querySelectorAll('[data-close]').forEach((button) => {
  button.addEventListener('click', () => {
    const target = button.dataset.close;
    if (target === 'modal') setVisible($('#modalBackdrop'), false);
    if (target === 'drawer') setVisible($('#drawer'), false);
  });
});

$('#zoomSelect').addEventListener('change', (event) => {
  document.body.style.zoom = event.target.value;
  window.dispatchEvent(new Event('resize'));
});

// Periodic layout mutation so the MutationObserver path can be exercised.
setInterval(() => {
  const badge = document.getElementById('heartbeat');
  if (!badge) {
    const span = document.createElement('span');
    span.id = 'heartbeat';
    span.textContent = ' ●';
    $('.topbar strong').appendChild(span);
  }
}, 5000);
