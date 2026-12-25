// Curve's words on its frame (shell/src/apps/shell/arshell/tokens.js): every one reads at
// WCAG's 4.5:1 and at APCA's Lc 60, the level we hold a label to (docs/design-system.md), on
// a Space of any colour, light and dark, resting, pointed at and active. No page and no Go:
// the colours alone, 4,096 of them across the whole cube, and our greys for a Space of none.
// Run: node shell/e2e/curve-tones.cjs   (from the repo root)

const fs = require('fs');
const path = require('path');
const { pathToFileURL } = require('url');

let failed = 0;
const check = (name, ok, detail) => {
  console.log(`${ok ? 'ok  ' : 'FAIL'} ${name}${ok ? '' : ` -> ${detail}`}`);
  if (!ok) failed++;
};

const rgba = (c) => (c[0] === '#' ? [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16)) : c.match(/[\d.]+/g).map(Number));
const over = (c, bg) => bg.map((v, i) => v + (c[i] - v) * (c[3] ?? 1));

function wcag(a, b) {
  const y = (c) => {
    const [r, g, bl] = c.map((v) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4));
    return 0.2126 * r + 0.7152 * g + 0.0722 * bl;
  };
  const [hi, lo] = [y(a), y(b)].sort((m, n) => n - m);
  return (hi + 0.05) / (lo + 0.05);
}

// APCA's lightness contrast (0.0.98G), as a magnitude, as settings.cjs has it.
function lightness(text, bg) {
  const y = (c) => {
    const [r, g, b] = c.map((v) => (v / 255) ** 2.4);
    const v = 0.2126729 * r + 0.7151522 * g + 0.072175 * b;
    return v < 0.022 ? v + (0.022 - v) ** 1.414 : v;
  };
  const [t, b] = [y(text), y(bg)];
  if (b > t) {
    const s = (b ** 0.56 - t ** 0.57) * 1.14;
    return s < 0.1 ? 0 : (s - 0.027) * 100;
  }
  const s = (b ** 0.65 - t ** 0.62) * 1.14;
  return s > -0.1 ? 0 : -(s + 0.027) * 100;
}

// The shared tones Curve starts from, light and dark, from Go's own source (tones.Neutral).
const go = fs.readFileSync(path.join(__dirname, '../../core/tones/tones.go'), 'utf8');
const palettes = [...go.slice(go.indexOf('func Neutral(')).matchAll(/return Palette\{([^}]*)\}/g)].slice(0, 2)
  .map((m) => Object.fromEntries([...m[1].matchAll(/"(--[a-z-]+)":\s*"([^"]+)"/g)].map((t) => [t[1], t[2]])));
const neutral = { dark: palettes[0], light: palettes[1] };

const levels = Array.from({ length: 16 }, (_, i) => (i * 17).toString(16).padStart(2, '0'));
const colours = levels.flatMap((r) => levels.flatMap((g) => levels.map((b) => `#${r}${g}${b}`)));
const spaces = ['', ...colours];

(async () => {
  const { arshellTones } = await import(pathToFileURL(path.join(__dirname, '../src/apps/shell/arshell/tokens.js')).href);
  // Each kind of words, its ink and what lies under it on the frame.
  const words = [
    ['a tab\'s name', '--g-ink'],
    ['a tab\'s name, pointed at', '--g-ink', '--g-row-hover'],
    ['the active tab\'s name', '--g-active-ink', '--g-row-active'],
    ['the address', '--g-ink', '--g-field'],
    ['New Tab', '--g-ink-muted'],
    ['New Tab, pointed at', '--g-ink-muted', '--g-row-hover'],
  ];
  for (const dark of [false, true]) {
    const scheme = dark ? 'dark' : 'light';
    const all = spaces.map((c) => [c || 'no colour', arshellTones(c, neutral[scheme], dark)]);
    // With the scene behind the bars too: the least Tint with no blur, over the colour hardest to
    // read on in any scene, as core/background/behind_test.go prints it. In dark the layer is
    // thicker here, 30% being 40.5% (arshell.css).
    const [least, scene] = dark ? [0.3 * 0.85 + 0.15, [1, 164, 144]] : [0.35, [190, 70, 183]];
    for (const [what, , under] of words) {
      const read = all.map(([name, t]) => {
        const solid = rgba(t['--g-frame']);
        const frame = over([...solid, least], scene);
        // In dark a row is 60% of what it is on the frame (arshell.css).
        const row = under && (dark ? [...over(rgba(t[under]), solid), 0.6] : rgba(t[under]));
        return [name, wcag(rgba(t['--g-ink']), row ? over(row, frame) : frame)];
      }).sort((m, n) => m[1] - n[1])[0];
      check(`${scheme}: ${what} reads over every scene, ${read[1].toFixed(2)} to 1 at the least`, read[1] >= 4.5, `on ${read[0]}`);
    }
    for (const [what, ink, under] of words) {
      const read = all.map(([name, t]) => {
        const frame = rgba(t['--g-frame']);
        const bg = under ? over(rgba(t[under]), frame) : frame;
        const text = over(rgba(t[ink]), bg);
        return { name, ratio: wcag(text, bg), lc: lightness(text, bg) };
      });
      const short = read.filter((r) => r.ratio < 4.5 || r.lc < 60);
      const least = (k) => read.reduce((a, b) => (b[k] < a[k] ? b : a));
      check(`${scheme}: ${what} reads on all ${read.length} colours, ${least('ratio').ratio.toFixed(1)}:1 and Lc ${least('lc').lc.toFixed(0)} at the least`,
        short.length === 0, `${short.length} too faint, such as ${short.slice(0, 3).map((r) => `${r.name} ${r.ratio.toFixed(1)}:1 Lc ${r.lc.toFixed(0)}`).join(', ')}`);
    }
  }
  for (const scheme of ['light', 'dark']) {
    const plain = arshellTones('', neutral[scheme], scheme === 'dark');
    check(`${scheme}: a Space of no colour has our own grey frame`, plain['--g-frame'] === neutral[scheme]['--frame'], plain['--g-frame']);
  }

  console.log(failed ? `${failed} FAILED` : 'all passed');
  process.exit(failed ? 1 : 0);
})();
