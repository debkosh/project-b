// What the real engine gives one of our pages, played by the dev server over HTTP: the
// server puts this in the shell's and the settings page's index.html, before their own
// scripts (npm run dev's server does the same). The page's channel is its folder, /shell/
// or /settings/, and whom it speaks for its address says, as it says to the server: a
// shell its window, ?window=<id> (1 when it names none), and the settings page its tab,
// ?tab=<id>.
//
//   chrome.send(channel, [body])   POSTs body to /<channel>/send, in order.
//   window.__shellReceive(json)    is called with each message on /<channel>/events.
//
// The engine delivers nothing before the page sets __shellReceive, and nothing the page
// sends is lost, so messages wait for the one and sends for the event stream to connect:
// Go's feed reaches only who is connected. And as the engine tells the timeline when the
// page's clock started before the page can say anything, the first send in line is that
// time, so no entry of the page's arrives before it.
//
// The engine takes each send before chrome.send returns, so a reload or a closed tab right
// after it loses nothing. Here a send is a request made once the one before it has been
// answered, as before, and on the page's pagehide the one on its way and those still waiting
// are made again, kept alive past it, as is a send made after it: those were dropped by a
// reload in the same tick. The one on its way then fails in the page that is going, which is
// not an error. As those requests go together, each names this load of the page and its place
// in line, and the server runs it after the ones before it, and once (sendOrder in main.go).
// Sends made at once all the time, or a request the page waits on, changed when the shell
// heard back, and the contract's checks of the shell read it too early (2026-12-04).
(() => {
  const channel = location.pathname.split('/')[1];
  const home = location.search;
  const load = `${performance.timeOrigin}-${Math.random().toString(36).slice(2)}`;
  let place = 0;
  const line = [];
  let sending = null;
  let leaving = false;
  // Chromium keeps 64 KiB of requests alive past a page; a larger send is not kept alive.
  const request = ([url, body, n], keepalive) => fetch(`${url}${url.includes('?') ? '&' : '?'}load=${load}&n=${n}`,
    { method: 'POST', body, keepalive });
  const next = () => {
    if (sending || !line.length) return;
    sending = line.shift();
    request(sending, false)
      .catch((err) => leaving || console.error('send failed', err))
      .finally(() => {
        sending = null;
        next();
      });
  };
  const kept = (send) => request(send, String(send[1]).length <= 16384).catch(() => {});
  const post = (url, body) => {
    if (leaving) return kept([url, body, place++]);
    line.push([url, body, place++]);
    next();
  };
  addEventListener('pagehide', () => {
    leaving = true;
    for (const send of [sending, ...line.splice(0)]) if (send) kept(send);
  });
  addEventListener('pageshow', () => (leaving = false));
  let open = false;
  const before = [];
  window.chrome ??= {};
  window.chrome.send = (name, [body]) => {
    if (open) post(`/${name}/send${home}`, body);
    else before.push([name, body]);
  };
  const connected = () => {
    if (open) return;
    open = true;
    post('/mock/origin', new URLSearchParams({ page: channel, t: performance.timeOrigin }));
    for (const [name, body] of before.splice(0)) post(`/${name}/send${home}`, body);
  };

  const waiting = [];
  let receive = null;
  Object.defineProperty(window, '__shellReceive', {
    get: () => receive,
    set(fn) {
      receive = fn;
      while (receive && waiting.length) receive(waiting.shift());
    },
  });
  const events = new EventSource(`/${channel}/events${home}`);
  events.onopen = connected;
  events.onmessage = (e) => (receive ? receive(e.data) : waiting.push(e.data));
})();
