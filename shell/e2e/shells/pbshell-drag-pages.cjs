// Dragging a tab into a page in Standard: ../tab-drag.cjs. pbshell-drag.cjs has its list.
// Run: node shell/e2e/shells/pbshell-drag-pages.cjs   (from the repo root, after `npm run build` in shell/)

require('../tab-drag.cjs').run('pbshell', 'standard');
