// The design system's --motion where el is, in ms. The built CSS minifies its 100ms to .1s,
// which parseFloat alone took for 0.1ms, so whatever waited a motion out ran at once.
export function motionMs(el) {
  const v = getComputedStyle(el).getPropertyValue('--motion').trim();
  const n = parseFloat(v) || 0;
  return v.endsWith('ms') ? n : v.endsWith('s') ? n * 1000 : n;
}
