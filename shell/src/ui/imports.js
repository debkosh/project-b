import { reactive } from 'vue';

// Bringing things over from another browser (docs/onboarding.md, docs/import.md): what the
// import wizard, in the welcome's step and Settings' Import, hears from Go and says of it.
// Each page's state.js hands Go's messages to importMessage.
//
// browsers: null until Go has looked, then each {id, name, locked, profiles: [{key, name,
//   counts: {bookmarks, folders, pages, passwords, extensions, spaces, favorites, pinned,
//   open, leftOut, spacesUnread}, primaryPassword, keychainAsks, keychains}]}; spaces are the names of Arc's, the
//   three after them how many it has in them all, leftOut how many items stay in Arc, and
//   spacesUnread says Arc's sidebar couldn't be read, so no Spaces are offered; keychainAsks says the system asks before its
//   passwords can be read; keychains are a folder-known browser's Safe Storage items to choose
//   its passwords' key from, when its folder doesn't say which. A locked one, Safari's
//   until the app has Full Disk Access, has nothing counted.
//   Extensions are counted only while they can be installed (the Extensions flag), and
//   passwords once there is a store for them (passwords says so).
// folder: what the last folder chosen was, {browser} or {error}, or {cancelled}; null
//   while none is asked for.
// runs: each import by its profile's key: {steps: {bookmarks: {state, result, error}}},
//   state "doing", "asking" (waiting on macOS's keychain questions, two for one key) or "done"; done once it
//   has ended, and how: "done", "cancelled", or "failed" when a step went 30 s with nothing
//   new (docs/ux-guide.md). Nothing outlives the page.
// file: what the last file brought, {kind, name, result} or {kind, name, error}.
export const imports = reactive({ browsers: null, passwords: false, folder: null, runs: {}, file: null });

export function importMessage(m) {
  switch (m.t) {
    case 'browsers':
      imports.browsers = m.browsers || [];
      imports.passwords = !!m.passwords;
      return true;
    case 'fileImported':
      imports.file = m;
      return true;
    case 'folder':
      imports.folder = m;
      return true;
    case 'importStep': {
      const run = imports.runs[m.key] || (imports.runs[m.key] = { steps: {}, done: false });
      // A passwords step whose keychain item didn't open them says which it was (keychain)
      // and those to choose another from (keychains).
      run.steps[m.step] = { state: m.state, result: m.result, error: m.error, wrongKey: m.wrongKey, keychain: m.keychain, keychains: m.keychains };
      return true;
    }
    case 'imported':
      if (imports.runs[m.key]) Object.assign(imports.runs[m.key], { done: true, how: m.how });
      return true;
    case 'importing':
      return true;
  }
  return false;
}

// startRun forgets what an earlier import of the profile showed, for a new one.
export function startRun(key) {
  imports.runs[key] = { steps: {}, done: false };
}

const number = (n) => n.toLocaleString('en');
export const plural = (n, one, many) => `${number(n)} ${n === 1 ? one : many}`;

// The kinds of things an import brings, in the order Go brings them.
export const kinds = [
  { id: 'spaces', label: 'Spaces' },
  { id: 'bookmarks', label: 'Bookmarks' },
  { id: 'history', label: 'History' },
  { id: 'passwords', label: 'Passwords' },
  { id: 'extensions', label: 'Extensions' },
];

// listed is names in a sentence: "Home, Work and Reading".
export const listed = (names) => new Intl.ListFormat('en-GB').format(names);

// choicesOf is what a profile can bring over, on platform, each {id, label, notes}, the
// notes a line each, as Go's import message names them.
export function choicesOf(p, platform = 'mac') {
  const c = p.counts || {};
  const notes = {
    spaces: c.spaces?.length && [
      `${listed(c.spaces)}, in ${c.spaces.length === 1 ? 'its colour' : 'their colours'}`,
      [c.favorites && plural(c.favorites, 'Favorite', 'Favorites'), c.pinned && plural(c.pinned, 'pinned tab', 'pinned tabs'), c.open && plural(c.open, 'open tab', 'open tabs')].filter(Boolean).join(' · '),
      c.leftOut && `${plural(c.leftOut, 'item', 'items')} can't come over`,
    ].filter(Boolean),
    bookmarks: c.bookmarks && [plural(c.bookmarks, 'bookmark', 'bookmarks')],
    history: c.pages && [plural(c.pages, 'page', 'pages')],
    passwords: c.passwords && [plural(c.passwords, 'password', 'passwords') + (p.keychainAsks && platform === 'mac' ? '. macOS asks you first' : '')],
    extensions: c.extensions && [plural(c.extensions, 'extension', 'extensions')],
  };
  return kinds.filter((k) => notes[k.id]).map((k) => ({ ...k, notes: notes[k.id] }));
}

// spacesBrought says whether an import on this page brought Arc's Spaces.
export const spacesBrought = () => Object.values(imports.runs).some((r) => r.steps.spaces?.result?.spaces.length > 0);

// holds is what a profile holds, in a line.
export function holds(p) {
  const c = p.counts || {};
  const parts = [
    c.spaces?.length && plural(c.spaces.length, 'Space', 'Spaces'),
    c.bookmarks && plural(c.bookmarks, 'bookmark', 'bookmarks'),
    c.pages && plural(c.pages, 'page', 'pages'),
    c.passwords && plural(c.passwords, 'password', 'passwords'),
    c.extensions && plural(c.extensions, 'extension', 'extensions'),
  ].filter(Boolean);
  return parts.length ? parts.join(' · ') : 'Nothing to bring over';
}

// aboutBrowser is a browser's line in the list: its lock, or its profiles.
export function aboutBrowser(b) {
  if (b.locked) return 'Needs Full Disk Access, once';
  if (b.profiles.length === 1) return holds(b.profiles[0]);
  return plural(b.profiles.length, 'profile', 'profiles');
}

// arcFileLines is what Arc's export file brought, as stepLines': its Spaces, all their tabs
// pinned, as the file doesn't say which were.
export function arcFileLines(r) {
  if (!r.spaces.length) return [{ text: 'No Spaces', state: 'done' }];
  const note = [r.pinned && plural(r.pinned, 'pinned tab', 'pinned tabs') + (r.folders ? ` in ${plural(r.folders, 'folder', 'folders')}` : ''), r.already && `${number(r.already)} here already`];
  const lines = [{ text: `${plural(r.spaces.length, 'Space', 'Spaces')}: ${listed(r.spaces)}`, note: note.filter(Boolean).join(' · '), state: 'done' }];
  if (r.skipped) lines.push({ text: `${plural(r.skipped, 'item', 'items')} left out`, note: r.skipped === 1 ? "It isn't a web page" : "They aren't web pages", state: 'done', left: true });
  return lines;
}

// stepLines is one kind's lines while it comes and once it has, on platform: {text, note,
// state, left, last}, state "doing", "done", "waiting" or "problem"; left is a line of something left out,
// which isn't a problem and didn't come, and last puts it after every kind's.
export function stepLines(kind, step, ended = false, platform = 'mac') {
  const label = kinds.find((k) => k.id === kind)?.label || kind;
  if (ended && (!step || step.state !== 'done')) return [{ text: label, note: 'Not brought over', state: 'done', left: true }];
  if (!step) return [{ text: label, state: 'waiting' }];
  const r = step.result;
  if (step.state === 'asking') return [{ text: label, note: platform === 'mac' ? 'Waiting for macOS: it may ask for your login password twice' : 'Waiting for you to unlock your keyring', state: 'doing' }];
  if (step.state === 'doing') {
    const far = kind === 'extensions' && r?.total ? `${number(r.done)} of ${number(r.total)}` : '';
    return [{ text: label, note: far, state: 'doing' }];
  }
  // A step that ended with nothing to show, as one that stalled: why, alone.
  if (step.error && !r) return [{ text: kind === 'passwords' ? "Passwords didn't come" : `${label} didn't come`, note: step.error, state: 'problem' }];
  const lines = [];
  if (kind === 'spaces') {
    if (r?.spaces.length) {
      const note = [r.favorites && plural(r.favorites, 'Favorite', 'Favorites'), r.pinned && plural(r.pinned, 'pinned tab', 'pinned tabs') + (r.folders ? ` in ${plural(r.folders, 'folder', 'folders')}` : ''), r.already && `${number(r.already)} here already`];
      lines.push({ text: `${plural(r.spaces.length, 'Space', 'Spaces')}: ${listed(r.spaces)}`, note: note.filter(Boolean).join(' · '), state: 'done' });
    } else lines.push({ text: 'No Spaces', state: 'done' });
    if (r?.open) lines.push({ text: plural(r.open, 'open tab', 'open tabs'), note: r.open === 1 ? 'It loads when you open it' : 'Each loads when you open it', state: 'done' });
    if (r?.skipped) lines.push({ text: `${plural(r.skipped, 'item', 'items')} left out`, note: "Such as easels, notes and Arc's own pages", state: 'done', left: true, last: true });
  } else if (kind === 'bookmarks') {
    if (r?.bookmarks) {
      lines.push({
        text: `${plural(r.bookmarks, 'bookmark', 'bookmarks')}${r.folders ? `, in ${plural(r.folders, 'folder', 'folders')}` : ''}`,
        note: [`under ${r.folder}`, r.skipped && `${number(r.skipped)} bookmarked already`].filter(Boolean).join(' · '),
        state: 'done',
      });
      if (r.readingList) lines.push({ text: `${plural(r.readingList, 'Reading List item', 'Reading List items')}, among them`, state: 'done' });
    } else {
      lines.push({ text: 'No new bookmarks', note: r?.skipped ? `${number(r.skipped)} bookmarked already` : '', state: 'done' });
    }
  } else if (kind === 'passwords') {
    if (step.error) return [{ text: "Passwords didn't come", note: step.error, state: 'problem' }];
    lines.push(passwordsLine(r));
  } else if (kind === 'history') {
    lines.push({ text: r?.pages ? `${plural(r.pages, 'page', 'pages')} of history` : 'No history', state: 'done' });
  } else if (kind === 'extensions' && r) {
    if (r.installed.length) lines.push({ text: `${plural(r.installed.length, 'extension', 'extensions')} installed`, note: r.installed.join(', '), state: 'done' });
    if (r.already.length) lines.push({ text: `${plural(r.already.length, 'extension', 'extensions')} installed already`, note: r.already.join(', '), state: 'done' });
    for (const f of r.failed) lines.push({ text: `${f.name} didn't install`, note: f.why, state: 'problem' });
    for (const s of r.skipped) lines.push({ text: `${s.name} left out`, note: s.why, state: 'done', left: true });
    if (!lines.length) lines.push({ text: 'No extensions to bring over', state: 'done' });
  }
  if (step.error) lines.push({ text: `Some couldn't be read: ${step.error}`, state: 'problem' });
  return lines;
}

// passwordsLine is what passwords brought, in a line.
export function passwordsLine(r) {
  if (!r?.added) return { text: 'No new passwords', note: r?.already ? `${number(r.already)} saved already` : '', state: 'done' };
  const note = [r.already && `${number(r.already)} saved already`, r.skipped && `${number(r.skipped)} left out`].filter(Boolean).join(' · ');
  return { text: plural(r.added, 'password', 'passwords'), note, state: 'done' };
}
