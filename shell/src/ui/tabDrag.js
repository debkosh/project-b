// Dragging a tab (docs/split-view.md, Dragging), the same in every shell that calls tabDrag
// once: from its row in a list, a split whole by the small drawing at its row's left, or a
// page of a split by its handle. Resting on a tab opens it and on a folded folder unfolds it;
// over a page, boxes show where letting go splits it; in the list a line shows where the tab
// goes, and a ring the folder that takes it. Let go anywhere else it does nothing, and the tab
// active before is active again, as on Escape.
//
// A pin, or a folder of them, drags in the list alone: beside another, into a folder, and a pin
// with its tab in this window among the tabs, which unpins it. A tab let go among the pins is
// pinned there.
//
// On a workspace's button a tab, a pin or a folder of pins goes to that workspace.
//
// Pointer events and not the browser's own drag, which would offer the tab to the page under
// the pointer. And by hand: a drag library holds the pointer by the row pressed, which goes
// when a rested tab opens and the list is drawn anew, and brings its own picture, marks and
// words, all of which are ours here.
//
// It reads what the shells' markup has: a list is a [role=tablist], a tab's row [data-tab], a
// split's [data-split] with its drawing .drawing, a group's header [data-group], a pin's
// [data-pin], a folder of pins' [data-pin-folder], the row that says it is empty
// [data-pin-empty], a workspace's button [data-workspace] in a row of them [data-workspaces], and a page's pane [data-page]. Its looks are .tab-hand, .tab-line, .tab-rest, .tab-veil and .tab-box in design.css.

import { onChange, send, state, tabLabel } from '@/sdk/shell.js';
import { boxAt, splitBoxes } from '@/sdk/splitBoxes.js';
import { closePinFolder, movePin, pinHolds, pinIndent, pinPlace, pinTab, unpin } from '@/sdk/pins.js';
import { moveSplit, splitOf, splitTab, tabsOf } from '@/sdk/splits.js';
import { toWorkspace } from '@/sdk/toWorkspace.js';
import { pushEscape } from './escape.js';

// How far a press moves before it is a drag, in pixels, and how long the pointer rests on a
// tab before it opens, in ms; the bar that says so fills in the time after the first 150.
const slop = 5;
const rest = 600;
// How near a list's end the pointer scrolls it, and by how much a frame.
const nearEnd = 24;
// How far past its edge a place among the pins holds, and what is in hand its side of the
// pointer, so that a hand that shakes there doesn't see the line jump.
const hold = 3;
const step = 8;

const svg = 'http://www.w3.org/2000/svg';

function make(cls, ...children) {
  const el = document.createElement('div');
  el.className = cls;
  el.append(...children);
  return el;
}

// sideIcon is a page with the half filled that the tab would take.
function sideIcon(side) {
  const el = document.createElementNS(svg, 'svg');
  el.setAttribute('viewBox', '0 0 28 28');
  el.setAttribute('aria-hidden', 'true');
  const rect = (cls, x, y, w, h) => {
    const r = document.createElementNS(svg, 'rect');
    for (const [k, v] of Object.entries({ class: cls, x, y, width: w, height: h, rx: cls === 'page' ? 4 : 1 })) r.setAttribute(k, v);
    el.append(r);
  };
  rect('page', 2, 2, 24, 24);
  if (side === 'left' || side === 'right') rect('half', side === 'left' ? 3 : 14, 3, 11, 22);
  else rect('half', 3, side === 'top' ? 3 : 14, 22, 11);
  return el;
}

const at = (el, x, y, w, h) => Object.assign(el.style, { left: `${x}px`, top: `${y}px`, ...(w === undefined ? {} : { width: `${w}px`, height: `${h}px` }) });
const inside = (r, x, y) => x >= r.left && x < r.right && y >= r.top && y < r.bottom;
const tabOf = (id) => state.tabs.find((t) => t.id === id);
const pinOf = (id) => state.pins.find((p) => p.id === id);
const pinRows = '[data-pin], [data-pin-folder], [data-pin-empty]';
// rowOf is the row in the list of what is in hand.
const rowOf = ({ pin, split, tab }) =>
  document.querySelector(pin ? `[role=tablist] :is([data-pin="${pin}"], [data-pin-folder="${pin}"])` : split ? `[role=tablist] [data-split="${split}"]` : `[role=tablist] [data-tab="${tab}"]`);

// tabDrag starts it for the document. gap is the pixels between two pages of a split, along
// says how a list lies, 'y' or 'x', group what the shell calls one with no name, and level how
// many pixels further in a folder's pins are. It returns the function that ends it.
//
// lifted is called as a tab is lifted, and ended when it is let go, with the tab that is then
// to be the active one, 0 where Go says which.
export function tabDrag({ gap, along, group: noun, level, lifted, ended }) {
  // The press, or null: what it is on, {tab}, {split} or {pin, tab} with the tab a pin has in
  // this window, 0 for none, and where it began. on, once it
  // has moved far enough to be a drag, is all it draws and knows.
  let press = null;
  let on = null;

  // rowsIn is a list's places: each pin's row, tab alone, split or group header with its rectangle.
  function rowsIn(list) {
    return [...list.querySelectorAll(pinRows + ', [data-group], [data-split], [data-tab]')]
      .filter((el) => el.matches('[data-split], [data-pin]') || !el.closest('[data-split], [data-pin]'))
      .map((el) => ({ el, r: el.getBoundingClientRect() }))
      .filter(({ r }) => r.width && r.height);
  }

  // whole is what moves in the list: the tab, or its split's tabs.
  const whole = () => (on.split ? tabsOf(state.splits.find((s) => s.id === on.split)?.root ?? { tab: 0 }) : [on.tab]);

  // pinsAt is listAt for a pin's row: {pins}, the place there as movePin has it, with its line,
  // or its ring for a folder that takes what is in hand.
  function pinsAt(el, r, part, found) {
    const at = pinOf(el.dataset.pin || el.dataset.pinFolder || el.dataset.pinEmpty);
    if (!at || (on.pin && pinHolds(state.pins, on.pin, at.id))) return found;
    const tab = tabOf(on.tab);
    const its = state.tabs.find((t) => t.pin === at.id);
    // A pin goes in no page, so no tab need open for it.
    if (its && !on.pin) found.rest = { key: `t${its.id}`, r, quiet: its.id === state.active, run: () => open(its.id) };
    const fits = on.pin ? pinOf(on.pin)?.workspace === at.workspace : tab && !tab.page && tab.url && tab.workspace === at.workspace;
    if (!fits) return found;
    if (at.isFolder && at.closed) found.rest = { key: `p${at.id}`, r, run: () => closePinFolder(at.id, false) };
    // Under an open folder's row is its first pin's place, so all but its top takes one in.
    const empty = !!el.dataset.pinEmpty;
    if (empty ? part < 2 / 3 : at.isFolder && part >= 0.25 && (part < 0.75 || !at.closed)) {
      if (pinOf(on.pin)?.folder === at.id) return found;
      return { ...found, ring: r, pins: { folder: at.id, before: '' }, say: `Add to ${at.title}` };
    }
    // Under the row that says Empty is after its folder.
    const place = pinPlace(state.pins, at, empty ? 1 : part, on.pin);
    if (!place) return found;
    const into = place.folder && pinOf(on.pin)?.folder !== place.folder;
    return { ...found, line: { r, before: place.above, inset: found.down ? pinIndent(place.depth, level) : 0 }, pins: place, say: into ? `Add to ${pinOf(place.folder).title}` : on.pin ? 'Move here' : 'Pin here' };
  }

  // listAt is where the list has the pointer: {rest}, what resting there opens; {line, move},
  // a line and the place among the window's tabs it stands for; or {ring, group}.
  function listAt(x, y) {
    // A hidden sidebar's list is inert, and still as wide as it was under what clips it.
    const list = [...document.querySelectorAll('[role=tablist]')].find((el) => !el.closest('[inert]') && inside(el.getBoundingClientRect(), x, y));
    if (!list) return null;
    const down = along(list) === 'y';
    const places = rowsIn(list);
    const over = places.find(({ r }) => inside(r, x, y));
    const last = places[places.length - 1];
    const past = last && (down ? y >= last.r.bottom : x >= last.r.right);
    // The space under the last pin's row, up to the next thing, is that row's: after it, and
    // after the folder it ends.
    const above = over || !down ? null : places.findLast((p) => p.r.bottom <= y);
    const under = above?.el.matches(pinRows) && !document.elementFromPoint(x, y)?.closest('button') && above;
    const { el, r } = over || under || (past ? last : {});
    if (!el) return { list, down };
    const part = over ? (down ? (y - r.top) / r.height : (x - r.left) / r.width) : 1;
    const mine = whole();
    const others = state.tabs.map((t) => t.id).filter((id) => !mine.includes(id));

    let ids;
    const found = { list, down, rest: null };
    if (el.matches(pinRows)) {
      const key = (f) => JSON.stringify([el.dataset, f.pins, !!f.ring]);
      const [here, ...near] = [0, -hold, hold].map((by) => pinsAt(el, r, part + by / (down ? r.height : r.width), { ...found }));
      const kept = near.find((f) => key(f) === on.place) || here;
      on.place = key(kept);
      return kept;
    }
    // Among the tabs a pin is its tab, and with none there is nothing to put there.
    if (on.pin && !tabOf(on.tab)) return found;
    if (el.dataset.group) {
      const group = state.groups.find((g) => g.id === el.dataset.group);
      if (!group) return { list, down };
      ids = group.tabs;
      const folded = group.collapsed;
      if (over && folded) found.rest = { key: `g${group.id}`, r, run: () => send({ t: 'editGroup', group: group.id, collapsed: false }) };
      // Under an open group's header is its first tab's place, so all but its top takes the tab in.
      if (on.pin && part >= 0.25) return found;
      if (over && part >= 0.25 && (part < 0.75 || !folded)) {
        if (mine.every((id) => tabOf(id)?.group === group.id) || mine.some((id) => tabOf(id)?.page)) return found;
        return { ...found, ring: r, group, say: `Add to ${group.name || noun}` };
      }
    } else {
      const split = el.dataset.split && splitOf(state, +el.querySelector('[data-tab]').dataset.tab);
      ids = split ? tabsOf(split.root) : [+el.dataset.tab];
      const hit = over && (split ? [...el.querySelectorAll('[data-tab]')].find((p) => inside(p.getBoundingClientRect(), x, y)) : el);
      const id = hit ? +hit.dataset.tab : 0;
      if (id && !mine.includes(id) && !on.pin) found.rest = { key: `t${id}`, r: hit.getBoundingClientRect(), quiet: id === state.active, run: () => open(id) };
      if (over && part >= 0.25 && part < 0.75) return found;
    }

    // A tab beside itself or its own split stays.
    const near = ids.filter((id) => others.includes(id));
    if (!near.length) return found;
    const before = part < 0.5;
    const index = before ? others.indexOf(near[0]) : others.indexOf(near[near.length - 1]) + 1;
    const now = state.tabs.findIndex((t) => t.id === mine[0]);
    // A tab in a group, or taken from a split, can stay at its place and still leave it.
    const stays = !on.pin && index === now && !(tabOf(mine[0])?.group || tabOf(ids[0])?.group) && (on.split || !splitOf(state, on.tab));
    if (stays) return found;
    return { ...found, line: { r, before }, index, next: others[index] || 0, say: on.pin ? 'Unpin here' : 'Move here' };
  }

  // spaceAt is the workspace whose button the pointer is at, for one that what is in hand can go
  // to: {ring, say, run}. The buttons are small, so each has the whole height of its row and half
  // the gap to the next; not where another button is over it.
  function spaceAt(x, y) {
    const under = document.elementFromPoint(x, y);
    const row = under?.closest('[data-workspaces]');
    if (!row || under.closest('button:not([data-workspace])')) return null;
    const el = [...row.querySelectorAll('[data-workspace]')].find((b) => {
      const r = b.getBoundingClientRect();
      const more = parseFloat(getComputedStyle(b.parentElement).columnGap) / 2 || 0;
      return x >= r.left - more && x < r.right + more;
    });
    const to = el && state.workspaces.find((w) => w.id === el.dataset.workspace);
    const mine = on.pin ? pinOf(on.pin) : tabOf(on.tab);
    const goes = to && mine && toWorkspace(mine, to, !!on.pin);
    return goes ? { ring: el.getBoundingClientRect(), say: goes.label, run: goes.run } : null;
  }

  // open makes a tab active for the pointer to go on into its page, the keyboard staying the
  // shell's, for Escape.
  function open(id) {
    if (id !== state.active) {
      on.opened = true;
      send({ t: 'activateTab', id });
      send({ t: 'focusShell' });
    }
    on.boxes = true;
  }

  // pagesNow is the pages shown and what each offers the tab: its boxes, none with say why.
  function pagesNow() {
    const tab = tabOf(on.tab);
    return [...document.querySelectorAll('[data-page]')].map((el) => {
      const b = el.getBoundingClientRect();
      const rect = { x: b.left, y: b.top, w: b.width, h: b.height };
      const id = +el.dataset.page;
      const page = tabOf(id);
      const none = (say = '') => ({ id, rect, boxes: [], say });
      if (!tab || !page || id === on.tab || tab.pin || page.pin || tab.workspace !== page.workspace) return none();
      if (tab.page && page.group) return none(`${tabLabel(tab)} can't go in a group`);
      const boxes = splitBoxes(rect, gap);
      return boxes.length ? { id, rect, boxes, say: '' } : none('No room here');
    });
  }

  // look finds what is under the pointer, draws it, and is what letting go there does.
  function look() {
    const { x, y } = on;
    const outside = x < 0 || y < 0 || x > innerWidth || y > innerHeight;
    const space = outside ? null : spaceAt(x, y);
    const list = outside ? null : listAt(x, y);
    const pages = on.split || on.pin || outside ? [] : pagesNow();
    const page = list ? null : pages.find(({ rect: r }) => x >= r.x && x < r.x + r.w && y >= r.y && y < r.y + r.h);
    if (page) on.boxes = true;
    const box = page && boxAt(page.boxes, x, y);

    resting(list?.rest);
    drawBoxes(on.boxes ? pages : [], page, box);
    drawLine(space || list);
    on.say.textContent = box ? box.label : page?.say || space?.say || list?.say || '';
    at(on.hand, 0, 0);
    const { width, height } = on.hand.getBoundingClientRect();
    // Under the pointer, or over it where there is no room, as on a Space's dot at the window's
    // foot, so that it doesn't cover what it is let go on. It stays over it until there is room
    // to spare, for a hand that shakes there.
    on.above = y + 12 + height > innerHeight - 4 - (on.above ? hold : 0);
    at(on.hand, Math.max(4, Math.min(x + 12, innerWidth - width - 4)), Math.max(4, on.above ? Math.min(y - 20, innerHeight - 24) - height : y + 12));
    // The rows are drawn anew as tabs open, so the mark goes on whichever is there now.
    const mine = rowOf(on);
    if (mine !== on.row) {
      on.row?.removeAttribute('data-dragged');
      mine?.setAttribute('data-dragged', '');
      on.row = mine;
    }
    return { outside, list, page, box, space };
  }

  function resting(what) {
    if (what?.key === on.rest?.key) return;
    clearTimeout(on.rest?.timer);
    on.bar.hidden = true;
    on.rest = null;
    if (!what) return;
    on.rest = {
      key: what.key,
      timer: setTimeout(() => {
        on.bar.hidden = true;
        what.run();
      }, rest),
    };
    if (what.quiet) return;
    at(on.bar, what.r.left + 8, what.r.bottom - 3, what.r.width - 16, 3);
    // Taken out and put back, so that its filling starts again.
    on.bar.remove();
    on.bar.hidden = false;
    on.layer.append(on.bar);
  }

  // drawBoxes lays a veil over each page with boxes, inside the active one's ring, and the
  // boxes on it as outlines. The page under the pointer has only the half the tab would take.
  function drawBoxes(pages, page, box) {
    const key = JSON.stringify([pages.map((p) => [p.id, p.rect, p.boxes.length]), page?.id, box?.side]);
    if (key === on.drawn) return;
    on.drawn = key;
    on.pages.replaceChildren(
      ...pages.filter((p) => p.boxes.length).flatMap((p) => {
        const far = page && p !== page ? ' far' : '';
        const veil = make('tab-veil' + far);
        const corner = getComputedStyle(document.querySelector(`[data-page="${p.id}"]`)).getPropertyValue('--card-radius');
        veil.style.borderRadius = corner && `calc(${corner} - 2px)`;
        at(veil, p.rect.x + 2, p.rect.y + 2, p.rect.w - 4, p.rect.h - 4);
        const hot = p === page && box;
        const boxes = (hot ? [box] : p.boxes).map((b) => {
          const el = hot ? make('tab-box hot') : make('tab-box' + far, sideIcon(b.side));
          el.dataset.side = b.side;
          const r = hot ? b.lands : b.at;
          at(el, r.x + 8, r.y + 8, r.w - 16, r.h - 16);
          return el;
        });
        return [veil, ...boxes];
      }),
    );
  }

  function drawLine(list) {
    const { line, ring, down } = list || {};
    on.line.hidden = !line;
    // At a row's edge the tab still opens after the rest, but one line is enough to read.
    on.bar.style.visibility = line ? 'hidden' : '';
    on.ring.hidden = !ring;
    if (ring) at(on.ring, ring.left, ring.top, ring.width, ring.height);
    if (!line) return;
    const { r, before, inset = 0 } = line;
    on.line.dataset.along = down ? 'y' : 'x';
    if (down) at(on.line, r.left + inset, (before ? r.top : r.bottom) - 1, r.width - inset, 2);
    else at(on.line, (before ? r.left : r.right) - 1, r.top, 2, r.height);
  }

  // Every frame while it lasts: the list scrolls under a still pointer, and the pages and
  // rows move as tabs open.
  function frame() {
    if (!on) return;
    const { list, down } = listAt(on.x, on.y) || {};
    if (list) {
      const r = list.getBoundingClientRect();
      const [p, from, to] = down ? [on.y, r.top, r.bottom] : [on.x, r.left, r.right];
      const by = p < from + nearEnd ? -step : p > to - nearEnd ? step : 0;
      if (by) list[down ? 'scrollTop' : 'scrollLeft'] += by;
    }
    look();
    on.frame = requestAnimationFrame(frame);
  }

  function begin(e) {
    const icons = (el) => [...(el?.querySelectorAll('img, .letter, .folder-icon') || [])].map((i) => i.cloneNode(true));
    const hand = make('tab-hand');
    const row = rowOf(press);
    if (press.split) hand.append(row.querySelector('.drawing').cloneNode(true), ...icons(row));
    else {
      const name = make('name');
      const pin = pinOf(press.pin);
      name.textContent = pin && (pin.isFolder || pin.named || !press.tab) ? pin.title || pin.url : tabLabel(tabOf(press.tab));
      hand.append(...icons(row).slice(0, 1), name);
    }
    const say = make('say');
    hand.append(say);
    const [line, ring, bar, pages] = [make('tab-line'), make('tab-ring'), make('tab-rest'), make('')];
    line.hidden = ring.hidden = bar.hidden = true;
    const layer = make('tab-drag', pages, ring, line, hand);
    document.body.append(layer);
    on = { ...press, x: e.clientX, y: e.clientY, was: state.active, layer, hand, say, line, ring, bar, pages, rest: null, boxes: false, opened: false };
    on.unescape = pushEscape(() => end(null));
    // On the document's root, which stays whatever the lists do.
    document.documentElement.setPointerCapture(e.pointerId);
    document.documentElement.dataset.tabDrag = '';
    // Until dragTab is off, no tab counts as left, so no video floats over the boxes
    // (docs/popout-video.md).
    send({ t: 'dragTab', on: true });
    lifted?.();
    on.frame = requestAnimationFrame(frame);
  }

  // end lets go: does what is there, or nothing for null, and takes all it drew away.
  function end(found) {
    const d = on;
    if (!d) {
      press = null;
      return;
    }
    clearTimeout(d.rest?.timer);
    cancelAnimationFrame(d.frame);
    d.row?.removeAttribute('data-dragged');
    d.layer.remove();
    d.unescape();
    delete document.documentElement.dataset.tabDrag;
    on = press = null;
    let next = 0;
    try {
      next = drop(d, found || {});
    } finally {
      // Last, for Go to look once at what it came to; and always, or no video floats again.
      send({ t: 'dragTab', on: false });
      ended?.(next);
    }
  }

  // drop does what is there, and returns the tab that is then to be the active one, 0 where
  // Go says which.
  function drop(d, { box, page, list, outside, space }) {
    if (box) {
      splitTab(d.tab, page.id, box.side);
      return d.tab;
    }
    if (space) {
      space.run();
      // The tab that takes over from the one gone is Go's to say.
      if (d.was === d.tab) return 0;
    } else if (list?.pins) {
      const { folder, before } = list.pins;
      if (d.pin) movePin(d.pin, folder, before);
      else pinTab(d.tab, folder, before);
    } else if (list?.line) {
      if (d.pin) unpin(d.pin);
      if (d.split) moveSplit(d.split, list.next);
      else send({ t: 'moveTab', id: d.tab, index: list.index });
    } else if (list?.ring) send({ t: 'addToGroup', id: d.tab || tabsOf(state.splits.find((s) => s.id === d.split).root)[0], group: list.group.id });
    else if (outside && d.tab && !tabOf(d.tab)?.pin && state.tabs.length > 1) {
      // A window of its own, as Move Tab to New Window has it.
      if (d.tab !== state.active) send({ t: 'activateTab', id: d.tab });
      send({ t: 'run', text: 'tab.moveToNewWindow' });
      return 0;
    }
    if (!tabOf(d.was)) return 0;
    if (d.opened) send({ t: 'activateTab', id: d.was });
    return d.was;
  }

  function down(e) {
    if (e.button !== 0 || e.pointerType === 'touch' || state.platform === 'android' || on) return;
    const grip = e.target.closest?.('.split-handle .grip');
    const drawing = e.target.closest?.('[role=tablist] [data-split] .drawing');
    // A folder's row is a button itself; one inside a row is its ×.
    const pin = e.target.closest?.('[role=tablist] :is([data-pin], [data-pin-folder])');
    const button = e.target.closest?.('button, input');
    const row = !button && e.target.closest?.('[role=tablist] [data-tab]');
    const tab = +(grip ? grip.closest('[data-page]') : row || null)?.dataset[grip ? 'page' : 'tab'] || 0;
    if (drawing) press = { split: drawing.closest('[data-split]').dataset.split, pin: '', tab: 0 };
    else if (pin && (!button || button === pin)) {
      const id = pin.dataset.pin || pin.dataset.pinFolder;
      press = { pin: id, tab: state.tabs.find((t) => t.pin === id)?.id || 0, split: '' };
    } else if (tab && tabOf(tab) && !tabOf(tab).pin) press = { pin: '', tab, split: '' };
    else return;
    Object.assign(press, { x: e.clientX, y: e.clientY, id: e.pointerId });
  }

  function move(e) {
    if (!press || e.pointerId !== press.id) return;
    // Let go where nothing told us.
    if (!(e.buttons & 1)) {
      end(null);
      return;
    }
    if (!on && Math.hypot(e.clientX - press.x, e.clientY - press.y) >= slop) begin(e);
    if (on) Object.assign(on, { x: e.clientX, y: e.clientY });
  }

  function up(e) {
    if (!press || e.pointerId !== press.id) return;
    if (!on) {
      press = null;
      return;
    }
    Object.assign(on, { x: e.clientX, y: e.clientY });
    end(look());
    // The click a press and a release on one row makes isn't one.
    const stop = (c) => {
      c.stopPropagation();
      c.preventDefault();
    };
    window.addEventListener('click', stop, { capture: true, once: true });
    setTimeout(() => window.removeEventListener('click', stop, true));
  }

  const cancel = (e) => press && e.pointerId === press.id && end(null);
  // The browser's own drag, of a row's icon, and its selecting of words.
  const no = (e) => press && e.preventDefault();
  const events = { pointerdown: down, pointermove: move, pointerup: up, pointercancel: cancel, dragstart: no, selectstart: no };
  for (const [name, fn] of Object.entries(events)) window.addEventListener(name, fn, true);
  // What is in hand went meanwhile: a tab closed, by its page or a key, or a pin unpinned.
  onChange((fields) => {
    if (on?.pin ? fields.pins && !pinOf(on.pin) : on && fields.tabs && !whole().some(tabOf)) end(null);
  });

  return () => {
    end(null);
    for (const [name, fn] of Object.entries(events)) window.removeEventListener(name, fn, true);
  };
}
