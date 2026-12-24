import { phone } from '@/phone.js';

// The Downloads control's answer to Go's downloadStarted, set once a Downloads control that
// peeks is mounted: a shell's connect gives downloadStarted: () => downloadsPanel.started().
export const downloadsPanel = {
  started() {},
};

// The folder a download is saved in, for its Details: a phone's finished download is its
// copy in the shared Downloads, a content:// address.
export const folder = (path) => (path.startsWith('content://') ? 'Downloads' : path.slice(0, path.lastIndexOf('/')) || '/');

// addressWords names the two addresses in a download's Details: From, and for a dangerous
// site's, stopped, the site it went Through; or where the file itself was at that site, what
// was Asked for and where it Came from.
export const addressWords = (d) => (d.viaLast ? ['Asked for', 'Came from'] : ['From', 'Through']);

// revealWords names a download's 'reveal' for the system the file is shown in, platform being
// Go's ("mac", "linux"; a phone's says "linux" too): Show in Downloads on a phone, the phone's
// Downloads app; Show in Finder on the Mac; Show in folder on Linux, whose file managers
// have no one name.
export const revealWords = (platform) => (phone ? 'Show in Downloads' : platform === 'mac' ? 'Show in Finder' : 'Show in folder');

// nameParts cuts a file's name in two for a line that may be too narrow for it
// (docs/design-system.md): the end, its last 12 characters with the extension, always
// shows whole, and the start is what gives way, so names that differ only at their end stay
// told apart. Drawn as two spans in a .cut-middle (design.css) kept by cutMiddle, which
// read as the whole name.
export function nameParts(name) {
  const s = name || '';
  return s.length > 24 ? [s.slice(0, -12), s.slice(-12)] : [s, ''];
}

// cutMiddle keeps a .cut-middle's two spans joined by an ellipsis with no gap on either
// side, when the line is too narrow for the name: the first span is as wide as the letters
// of it that fit whole, and the second starts with the ellipsis (.cut). A Svelte action,
// and vCutMiddle for Vue; it measures again as the line's width or the name changes.
let pen = null;
export function cutMiddle(node) {
  const head = node.firstElementChild;
  const draw = () => {
    head.style.width = '';
    node.classList.remove('cut');
    if (head.scrollWidth <= head.clientWidth) return;
    node.classList.add('cut');
    pen ||= document.createElement('canvas').getContext('2d');
    const style = getComputedStyle(head);
    pen.font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
    const text = head.textContent;
    const room = head.clientWidth;
    let fit = 0;
    for (let most = text.length; fit < most; ) {
      const n = (fit + most + 1) >> 1;
      if (pen.measureText(text.slice(0, n)).width <= room) fit = n;
      else most = n - 1;
    }
    head.style.width = `${pen.measureText(text.slice(0, fit).trimEnd()).width}px`;
  };
  const sizes = new ResizeObserver(draw);
  sizes.observe(node);
  return { update: draw, destroy: () => sizes.disconnect() };
}

export const vCutMiddle = {
  mounted: (el) => (el.cutMiddle = cutMiddle(el)),
  updated: (el) => el.cutMiddle.update(),
  unmounted: (el) => el.cutMiddle.destroy(),
};
