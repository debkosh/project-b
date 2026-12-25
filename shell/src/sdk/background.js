// The picture behind the new tab (docs/wallpapers.md): Go draws it and sends it as an image to
// whoever asked. ui/background.js shows it, and ui/backgroundPanel.js chooses it.

import { send } from './channel.js';

let last = 0;
const asked = new Map();

function ask(t, request) {
  return new Promise((take) => {
    asked.set(++last, take);
    send({ t, id: last, ...request });
  });
}

// askPicture asks for the picture, w × h in device pixels, for dark or light; choice is one to
// try before it is kept, and show 'sun', 'moon' or 'phase' has that one up whatever the time.
// The answer's src is its address, '' for none. With behind, the device pixels in a point, it is
// the one behind the bars, and layer is how much of the frame's colour lies over it, 0 to 1.
export const askPicture = (request) => ask('background', request);

// askChoices asks what the panel offers: scenes, each {id, name, sky, moves, thumb, parts}, a
// part {label, own, shown}; and sets, each {colours, strong, shown}. w × h is a thumbnail's size.
export const askChoices = (request) => ask('backgroundChoices', request);

// askMoves asks for what moves over that picture, from is how many seconds the scene has moved
// before. The answer is seconds, how long it plays, and moves, each {src, wide, high, stay,
// frames} (core/background/moves.go), none while Movement is off.
export const askMoves = (request) => ask('backgroundMoves', request);

export function takeBackground(m) {
  asked.get(m.id)?.(m);
  asked.delete(m.id);
}

// Settings asks for the panel as it opens a new tab, which may not be drawn yet: the ask waits
// for the new tab that takes it.
let wanted = false;
let open = null;
export function wantPanel() {
  wanted = true;
  open?.();
}
export function onWantPanel(fn) {
  open = fn;
}
export function takeWant() {
  const was = wanted;
  wanted = false;
  return was;
}
