// The homepage is readable whatever the demo's core does (core/cmd/webdemo/web/stage.js): with
// the core held back, failing, or late, a visitor reads the page and reaches a download within
// seconds, on a desktop and a phone. A late core is offered, never put under the reader; one in
// time opens the desktop as ever. The core here is an empty module, and the desktop a blank page.
// Run: node shell/e2e/homepage-first.cjs   (from the repo root). Pictures: build/e2e/homepage-first-*.png

const { chromium } = require('playwright');
const fs = require('fs');
const http = require('http');
const path = require('path');

const root = path.join(__dirname, '..', '..');
const web = path.join(root, 'core/cmd/webdemo/web');
const out = path.join(root, 'build/e2e');
fs.mkdirSync(out, { recursive: true });
let failed = 0;
const check = (ok, what) => { console.log(`${ok ? 'ok  ' : 'FAIL'} ${what}`); if (!ok) failed++; };

const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.json': 'application/json', '.mp4': 'video/mp4', '.jpg': 'image/jpeg', '.webp': 'image/webp', '.png': 'image/png', '.vtt': 'text/vtt' };
const made = {
  'wasm_exec.js': 'class Go { importObject = {}; run() { globalThis.pbcore = {}; globalThis.pbcoreReady(); } }',
  'os.html': '<title>desktop</title><button id="app-icon"><img alt=""></button>',
  'shells.json': fs.readFileSync(path.join(root, 'core/shells/registry.json')),
};

// serve gives the site, with core.wasm answered by core(res).
function serve(core) {
  const server = http.createServer((req, res) => {
    const name = new URL(req.url, 'http://x').pathname.slice(1) || 'index.html';
    if (name === 'core.wasm') return core(res);
    let body = made[name];
    try { body ??= fs.readFileSync(path.join(web, name === 'mock-page.html' ? 'page.html' : name)); } catch { res.writeHead(404); return res.end(); }
    if (name === 'mock-page.html') body = String(body).replace('<head>', '<head><script src="shim.js"></script>').replaceAll('{{VERSION}}', '1.2.3');
    res.writeHead(200, { 'Content-Type': types[path.extname(name)] || 'application/octet-stream' });
    res.end(body);
  });
  return new Promise((r) => server.listen(0, '127.0.0.1', () => r(server)));
}
const send = (res) => { res.writeHead(200, { 'Content-Type': 'application/wasm' }); res.end(Buffer.from([0, 0x61, 0x73, 0x6d, 1, 0, 0, 0])); };

const sizes = {
  desktop: { viewport: { width: 1280, height: 800 } },
  phone: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, userAgent: 'Mozilla/5.0 (Linux; Android 14) Chrome/140 Mobile' },
};

// readable: a download in the page is on screen once scrolled to, and nothing covers it.
async function readable(page, within) {
  const dl = page.locator('#page iframe').contentFrame().locator('.dl.primary');
  await dl.waitFor({ state: 'visible', timeout: within });
  await page.locator('#intro').waitFor({ state: 'detached', timeout: 3000 });
  await dl.scrollIntoViewIfNeeded();
  await dl.click({ trial: true, timeout: 3000 });
  return dl.getAttribute('href');
}

async function run(browser, size) {
  const at = async (name, core, visit) => {
    const server = await serve(core);
    const context = await browser.newContext(sizes[size]);
    const page = await context.newPage();
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    try {
      await page.goto(`http://127.0.0.1:${server.address().port}/`);
      await visit(page);
      check(!errors.length, `${size}, ${name}: no errors in the page ${errors.join(' | ')}`);
    } catch (e) {
      check(false, `${size}, ${name}: ${e.message.split('\n')[0]}`);
    }
    await page.screenshot({ path: path.join(out, `homepage-first-${size}-${name}.png`) });
    await context.close();
    server.closeAllConnections();
    server.close();
  };
  const offer = (page) => page.getByRole('button', { name: 'Open the live demo' });
  const desktop = (page) => page.locator('#desktop');

  let late;
  await Promise.all([
    at('held', () => {}, async (page) => {
      const href = await readable(page, 14000);
      check(/^https:.*releases/.test(href), `${size}, held: the page is there by itself, its download within reach`);
      check(await offer(page).count() === 0 && await desktop(page).isHidden(), `${size}, held: no demo is offered before it's ready`);
    }),
    at('skipped', () => {}, async (page) => {
      // The offer of full screen goes first, on a desktop.
      const later = page.getByRole('button', { name: 'Not now' });
      if (size === 'desktop') await later.click();
      await page.locator('#intro p.shown').first().waitFor();
      const t = Date.now();
      await page.mouse.click(200, 200);
      await readable(page, 2000);
      check(Date.now() - t < 2500, `${size}, skipped: a press goes to the page at once`);
    }),
    at('failing', (res) => { res.writeHead(500); res.end(); }, async (page) => {
      await page.waitForURL(/mock-page\.html\?nocore/, { timeout: 14000 });
      check(await page.locator('.dl.primary').isVisible() && await page.locator('.elsewhere').isVisible(), `${size}, failing: the page, with a word on why`);
    }),
    at('cut-off', (res) => { res.writeHead(200, { 'Content-Type': 'application/wasm', 'Content-Length': 1000 }); res.write(Buffer.from([0, 0x61])); setTimeout(() => res.destroy(), 11000); }, async (page) => {
      await readable(page, 14000);
      await page.waitForTimeout(3000);
      check(await offer(page).count() === 0 && await page.locator('#page iframe').isVisible(), `${size}, cut off while reading: the page stays, with no demo offered`);
    }),
    at('late', (res) => { late = res; }, async (page) => {
      await readable(page, 14000);
      const frame = page.frames().find((f) => f.url().includes('mock-page.html'));
      await frame.evaluate(() => { document.documentElement.style.scrollBehavior = 'auto'; scrollTo(0, 900); });
      send(late);
      await offer(page).waitFor({ timeout: 5000 });
      await page.waitForTimeout(700);
      check(await frame.evaluate(() => scrollY) === 900 && await desktop(page).isHidden(), `${size}, late: the reader stays where they were, and the demo is offered`);
      await page.screenshot({ path: path.join(out, `homepage-first-${size}-offer.png`) });
      const [shown, button] = [await page.locator('#page iframe').boundingBox(), await offer(page).boundingBox()];
      check(button.y >= shown.y + shown.height && button.y + button.height <= page.viewportSize().height, `${size}, late: the offer has its own room below the page, over none of it`);
      await offer(page).click();
      await desktop(page).waitFor({ state: 'visible', timeout: 3000 });
      check(await page.locator('#page').count() === 0, `${size}, late: a press opens the demo`);
    }),
    at('in-time', (res) => setTimeout(() => send(res), 1000), async (page) => {
      await page.evaluate(() => { new MutationObserver(() => { if (document.getElementById('page')) window.sawPage = true; }).observe(document.body, { childList: true }); });
      await desktop(page).waitFor({ state: 'visible', timeout: 14000 });
      check(!(await page.evaluate(() => window.sawPage)), `${size}, in time: the desktop opens as ever, with no page before it`);
    }),
  ]);
}

(async () => {
  const browser = await chromium.launch(process.env.PB_CHROME ? { executablePath: process.env.PB_CHROME } : {});
  await run(browser, 'desktop');
  await run(browser, 'phone');
  await browser.close();
  console.log(failed ? `${failed} FAILED` : 'homepage-first: all passed');
  process.exit(failed ? 1 : 0);
})();
