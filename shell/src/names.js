// The names sites show by (docs/ux-guide.md, "Site names"). A host in other letters is in
// an address in its xn-- form; the engine decides whether it shows in its own letters, with
// Chromium's spoof check, and Go adds its answers to each message holding one, as "names":
// each such host to its name. The bridge keeps them here before the message is handled, so
// whatever it draws finds them. A shell never decodes a name itself: a host not here shows
// as the address has it.

const names = {};

// learnNames keeps a message's names.
export function learnNames(msg) {
  if (msg && msg.names) Object.assign(names, msg.names);
}

// siteName is the name a host shows by, as it is when it has no other.
export function siteName(host) {
  return names[host] ?? host;
}

// hostName is the name an address's host shows by, with its port, as URL's host is, and ''
// for an address with none. It throws on what isn't an address, as new URL does.
export function hostName(url) {
  const u = new URL(url);
  const name = siteName(u.hostname);
  return u.port ? `${name}:${u.port}` : name;
}

// shownAddress is an address as a field or a list shows it whole: its host by its name,
// the rest as it is. Copied or sent, the address itself goes (addressOf).
export function shownAddress(url) {
  try {
    const host = new URL(url).hostname;
    const name = names[host];
    const at = url.indexOf('://');
    if (!name || at < 0) return url;
    const i = url.toLowerCase().indexOf(host, at + 3);
    return i < 0 ? url : url.slice(0, i) + name + url.slice(i + host.length);
  } catch {
    return url;
  }
}

// addressOf is the address a field's text stands for: address itself while the text is
// still how it shows, so Enter on it, or a copy of it, is the address and not its name;
// else the text as typed.
export function addressOf(text, address) {
  return address && text === shownAddress(address) ? address : text;
}
