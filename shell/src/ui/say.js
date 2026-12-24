// say tells a screen reader what an action did where nothing it is on changes to say so.
let el = null;

export function say(text) {
  if (!el) {
    el = document.createElement('div');
    el.setAttribute('role', 'status');
    el.className = 'ui-said';
    document.body.append(el);
  }
  // Emptied first, and the words a moment later: a reader hears a change, so the same words
  // twice are said twice, and a status needs to be there before its words are.
  el.textContent = '';
  setTimeout(() => (el.textContent = text), 50);
}
