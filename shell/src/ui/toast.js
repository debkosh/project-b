// toast says in a few words, over the window's foot, what an action did where nothing else shows
// it, and a screen reader hears it too.
let el = null;
let timer = 0;

export function toast(text) {
  if (!el) {
    el = document.createElement('div');
    el.setAttribute('role', 'status');
    el.className = 'ui-toast';
    document.body.append(el);
  }
  clearTimeout(timer);
  // As in say.js: the words come a moment after the status, so that a reader hears them.
  el.textContent = '';
  timer = setTimeout(() => {
    el.textContent = text;
    timer = setTimeout(() => (el.textContent = ''), 1600);
  }, 50);
}
