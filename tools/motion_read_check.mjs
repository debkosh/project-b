// The design system's --motion, as the shell's code waits it out (shell/src/ui/motion.js): the
// built CSS minifies 100ms to .1s, which parseFloat alone took for 0.1ms, so a card's slide out
// closed it at once. Fails on any read of --motion in shell/src but motion.js's, and unless
// motionMs gives 100 for the value the built mwshell.css actually holds, and for 100ms and 0ms.
// Run after the shell's build: node tools/motion_read_check.mjs
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), '..');
let failed = 0;
const check = (name, ok, detail = '') => {
  console.log(`${ok ? 'ok  ' : 'FAIL'} ${name}${ok || !detail ? '' : ' -> ' + detail}`);
  if (!ok) failed++;
};

const reads = [];
const walk = (dir) => {
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name);
    if (e.isDirectory()) walk(p);
    else if (/\.(js|svelte|vue)$/.test(e.name) && !p.endsWith(path.join('ui', 'motion.js')) && /getPropertyValue\(\s*['"]--motion['"]/.test(fs.readFileSync(p, 'utf8'))) reads.push(path.relative(root, p));
  }
};
walk(path.join(root, 'shell/src'));
check('--motion is read only through ui/motion.js', reads.length === 0, reads.join(', '));

const css = fs.readFileSync(path.join(root, 'shell/dist/shell/mwshell/mwshell.css'), 'utf8');
const built = css.match(/--motion:\s*([^;}]+)/)?.[1].trim();
const { motionMs } = await import(path.join(root, 'shell/src/ui/motion.js'));
const as = (v) => {
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => ` ${v}` });
  return motionMs({});
};
check(`the built CSS's --motion, ${built}, reads as 100ms`, as(built) === 100, String(as(built)));
check('100ms reads as 100ms, .1s as 100ms and 0ms as 0', as('100ms') === 100 && as('.1s') === 100 && as('0ms') === 0 && as('0s') === 0);
console.log(failed ? `${failed} FAILED` : 'all passed');
process.exit(failed ? 1 : 0);
