// The translate script (docs/translate.md, "What the page script does"): run in each frame of
// a web page, in a world of its own that the page's scripts can't reach. It tells Go the
// frame is there and, in the tab's own frame, a sample of the page's text for its language.
// On Go's word it walks the document into blocks, sends them to be translated, the ones on
// screen first, and puts each translation back into the page's own nodes; it keeps every
// original to put back on Show original. It knows nothing of languages or models: Go does
// (core/translate, core/app/translate.go).
//
// It speaks through a transport its carrier gives it, at globalThis.__pbTranslateTransport
// before this file runs: transport.send(type, payload) to Go, transport.receive(handler) for
// Go's. Out: "ready" {top, lang, sample} once the page has settled, "blocks" {id, html,
// blocks}, "done" {} when nothing is waiting. In: "translate" {}, "translated" {id,
// blocks}, "original" {}.
(() => {
  const SAMPLE = 4000; // letters of the page's text for its language
  const BATCH = 6000; // letters a batch carries at most
  const BATCH_BLOCKS = 40;
  const SKIP = new Set(['SCRIPT', 'STYLE', 'NOSCRIPT', 'TEMPLATE', 'CODE', 'PRE', 'KBD', 'SAMP', 'VAR',
    'TEXTAREA', 'INPUT', 'SELECT', 'OPTION', 'SVG', 'MATH', 'CANVAS', 'IFRAME', 'OBJECT', 'EMBED', 'VIDEO', 'AUDIO']);
  // Elements that sit inside a line of text: a block's inner HTML carries them, marked.
  const INLINE = new Set(['A', 'ABBR', 'B', 'BDI', 'BDO', 'BR', 'CITE', 'DATA', 'DFN', 'EM', 'FONT', 'I', 'IMG',
    'INS', 'DEL', 'LABEL', 'MARK', 'Q', 'RUBY', 'RT', 'RP', 'S', 'SMALL', 'SPAN', 'STRONG', 'SUB', 'SUP', 'TIME',
    'U', 'WBR', 'BIG', 'TT', 'STRIKE', 'NOBR']);
  const ATTRS = ['title', 'alt', 'placeholder', 'aria-label'];

  function translateScript(transport) {
    const top = window === window.top;
    let on = false; // translating, or translated
    let applying = false; // our own changes, which the observer ignores
    let nextBatch = 1;
    let waiting = null; // the batch Go has, {id, items}
    const queue = []; // items not yet sent: {el, kind: 'html'|'attr', attr}
    let queued = new WeakSet(); // elements and text queued or done
    const originals = []; // {el, nodes} or {el, attr, value}, to put back

    const hasText = (s) => /\p{L}/u.test(s || '');
    const skipped = (el) => {
      for (let e = el; e && e.nodeType === 1; e = e.parentElement) {
        if (SKIP.has(e.tagName) || e.getAttribute('translate') === 'no' || e.classList.contains('notranslate') ||
            e.isContentEditable) return true;
      }
      return false;
    };
    // A block: an element with text of its own whose element children are all inline.
    const isBlock = (el) => {
      let text = false;
      for (const n of el.childNodes) {
        if (n.nodeType === 3) {
          if (hasText(n.data)) text = true;
        } else if (n.nodeType === 1) {
          if (!INLINE.has(n.tagName) || SKIP.has(n.tagName)) return false;
          if (n.querySelector && [...n.querySelectorAll('*')].some((d) => !INLINE.has(d.tagName))) return false;
          if (hasText(n.textContent)) text = true;
        }
      }
      return text;
    };

    // The blocks and attributes under root, not queued yet.
    function collect(root) {
      if (!root || root.nodeType !== 1 || skipped(root)) return;
      const walk = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT, {
        acceptNode: (el) => {
          if (SKIP.has(el.tagName) || el.getAttribute('translate') === 'no' || el.classList.contains('notranslate') ||
              el.isContentEditable) return NodeFilter.FILTER_REJECT;
          return NodeFilter.FILTER_ACCEPT;
        },
      });
      for (let el = walk.currentNode; el; el = walk.nextNode()) {
        for (const a of ATTRS) {
          if (hasText(el.getAttribute(a)) && !queued.has(el)) queue.push({ el, kind: 'attr', attr: a });
        }
        if (queued.has(el)) continue;
        if (isBlock(el)) {
          queued.add(el);
          queue.push({ el, kind: 'html' });
          // Its inline children are in it already; their attributes still go.
          for (const d of el.querySelectorAll('*')) {
            for (const a of ATTRS) if (hasText(d.getAttribute(a))) queue.push({ el: d, kind: 'attr', attr: a });
            queued.add(d);
          }
        } else {
          // Text of its own beside blocks: each such run goes alone, as text.
          for (const n of el.childNodes) {
            if (n.nodeType === 3 && hasText(n.data) && !queued.has(n)) {
              queued.add(n);
              queue.push({ el: n, kind: 'text' });
            }
          }
        }
      }
    }

    // Where an item is from the screen: 0 on it, else how far off, so the screen goes first.
    const distance = (it) => {
      const el = it.el.nodeType === 1 ? it.el : it.el.parentElement;
      if (!el || !el.isConnected) return Infinity;
      const r = el.getBoundingClientRect();
      if (r.width === 0 && r.height === 0) return 1e9;
      if (r.bottom >= 0 && r.top <= innerHeight) return 0;
      return r.top > innerHeight ? r.top - innerHeight : -r.bottom;
    };

    // A block's inner HTML, each element marked by its place, with no other attributes: the
    // engine keeps the marks around the words they were around.
    const marked = (el) => {
      const copy = el.cloneNode(true);
      const elements = [...el.querySelectorAll('*')];
      [...copy.querySelectorAll('*')].forEach((c, i) => {
        for (const a of [...c.attributes]) c.removeAttribute(a.name);
        c.setAttribute('i', String(i));
      });
      return { html: copy.innerHTML, elements };
    };

    function send() {
      if (waiting || !on) return;
      queue.sort((a, b) => distance(a) - distance(b));
      // A whole batch is HTML, or text: blocks first.
      const html = queue.length && queue[0].kind === 'html';
      const items = [];
      let size = 0;
      for (let i = 0; i < queue.length && items.length < BATCH_BLOCKS; ) {
        const it = queue[i];
        if ((it.kind === 'html') !== html) { i++; continue; }
        const src = it.kind === 'html' ? marked(it.el) : null;
        const text = src ? src.html : it.kind === 'attr' ? it.el.getAttribute(it.attr) : it.el.data;
        if (!it.el.isConnected || !hasText(text)) { queue.splice(i, 1); continue; }
        if (items.length && size + text.length > BATCH) break;
        queue.splice(i, 1);
        items.push({ ...it, text, elements: src && src.elements });
        size += text.length;
      }
      if (!items.length) {
        transport.send('done', {});
        return;
      }
      waiting = { id: nextBatch++, items };
      transport.send('blocks', { id: waiting.id, html, blocks: items.map((it) => it.text) });
    }

    // Puts a block's translation in place: its marked elements are the page's own, moved to
    // where the translation puts them; its text is new.
    function putBlock(it, html) {
      if (!it.el.isConnected) return;
      const t = document.createElement('template');
      t.innerHTML = html;
      const used = new Set();
      const rebuild = (from, into) => {
        for (const n of [...from.childNodes]) {
          if (n.nodeType === 3) {
            into.appendChild(document.createTextNode(n.data));
          } else if (n.nodeType === 1) {
            const i = Number(n.getAttribute('i'));
            const own = Number.isInteger(i) && !used.has(i) ? it.elements[i] : null;
            if (!own) {
              rebuild(n, into);
              continue;
            }
            used.add(i);
            const kept = [...own.childNodes];
            while (own.firstChild) own.removeChild(own.firstChild);
            // An element with no text of its own, an image, keeps its children.
            if (!n.childNodes.length) kept.forEach((k) => own.appendChild(k));
            else rebuild(n, own);
            into.appendChild(own);
          }
        }
      };
      originals.push({ el: it.el, nodes: [...it.el.childNodes] });
      const out = document.createDocumentFragment();
      rebuild(t.content, out);
      while (it.el.firstChild) it.el.removeChild(it.el.firstChild);
      it.el.appendChild(out);
    }

    function put(id, blocks) {
      if (!waiting || waiting.id !== id || !on) return;
      const items = waiting.items;
      waiting = null;
      applying = true;
      try {
        items.forEach((it, i) => {
          const got = blocks[i];
          if (typeof got !== 'string') return;
          if (it.kind === 'html') putBlock(it, got);
          else if (it.kind === 'attr') {
            originals.push({ el: it.el, attr: it.attr, value: it.el.getAttribute(it.attr) });
            it.el.setAttribute(it.attr, got);
          } else {
            originals.push({ el: it.el, value: it.el.data });
            // Text beside blocks keeps the spaces around it.
            const lead = it.el.data.match(/^\s*/)[0], tail = it.el.data.match(/\s*$/)[0];
            it.el.data = lead + got.trim() + tail;
          }
        });
      } finally {
        observer.takeRecords();
        applying = false;
      }
      send();
    }

    function original() {
      on = false;
      waiting = null;
      queue.length = 0;
      observer.disconnect();
      applying = true;
      for (const o of originals.reverse()) {
        if (o.nodes) {
          while (o.el.firstChild) o.el.removeChild(o.el.firstChild);
          o.nodes.forEach((n) => o.el.appendChild(n));
        } else if (o.attr) {
          o.el.setAttribute(o.attr, o.value);
        } else {
          o.el.data = o.value;
        }
      }
      originals.length = 0;
      applying = false;
      // What was done may be done again.
      queued = new WeakSet();
    }

    // Text the page adds or changes while translated goes too.
    const observer = new MutationObserver((records) => {
      if (applying || !on) return;
      for (const r of records) {
        if (r.type === 'childList') r.addedNodes.forEach((n) => (n.nodeType === 1 ? collect(n) : n.nodeType === 3 && n.parentElement && collect(n.parentElement)));
        else if (r.type === 'characterData' && r.target.parentElement) {
          const p = r.target.parentElement.closest('*');
          if (p) { queued.delete(p); collect(p); }
        }
      }
      send();
    });

    let scrolled = 0;
    addEventListener('scroll', () => {
      // The order follows the screen; a batch already with Go keeps its place.
      clearTimeout(scrolled);
      scrolled = setTimeout(send, 150);
    }, { passive: true, capture: true });

    transport.receive((type, payload) => {
      if (type === 'translate') {
        if (on) return;
        on = true;
        collect(document.body);
        observer.observe(document.body, { childList: true, subtree: true, characterData: true });
        send();
      } else if (type === 'translated') {
        put(payload.id, payload.blocks || []);
      } else if (type === 'original') {
        original();
      }
    });

    // Ready once the page has loaded and been still a moment: the tab's own frame with a
    // sample of what it shows, for its language.
    const ready = () => {
      const lang = document.documentElement.getAttribute('lang') || '';
      let sample = '';
      if (top && document.body) sample = (document.body.innerText || '').replace(/\s+/g, ' ').slice(0, SAMPLE);
      transport.send('ready', { top, lang, sample });
    };
    const settle = () => setTimeout(ready, 400);
    if (document.readyState === 'complete') settle();
    else addEventListener('load', settle, { once: true });
  }

  const transport = globalThis.__pbTranslateTransport;
  if (transport) translateScript(transport);
  else globalThis.translateScript = translateScript;
})();
