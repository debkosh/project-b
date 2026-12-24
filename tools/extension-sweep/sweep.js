// Calls every chrome.* function there is, one at a time, in its page and then in its worker, and
// puts a listener on every event, telling the server in server.js before and after each
// (tools/drive_extensions.py). A refusal is a fine answer; ending the app is not. The arguments
// are guessed from what each refusal says is missing, so a few never get past theirs.
const LEFT_OUT = /^(runtime\.(reload|restart)|management\.(uninstallSelf|uninstall|setEnabled)|tabs\.(remove|discard|goBack|goForward|reload|update)|windows\.(remove|update)|browsingData\..*|test\..*)$/;
const names = (o, path, depth, out) => {
  for (const k of Object.getOwnPropertyNames(o)) {
    let v; try { v = o[k]; } catch { continue; }
    const name = path ? `${path}.${k}` : k;
    if (typeof v === 'function' && /^[a-z]/.test(k)) out.push([name, o, v]);
    else if (v && typeof v === 'object' && depth < 3 && !/^on[A-Z]/.test(k)) names(v, name, depth + 1, out);
  }
  return out;
};
const sample = (type) => type.startsWith('integer') || type.startsWith('number') || type.startsWith('double') ? 1 : type.startsWith('boolean') ? true
  : type.startsWith('array') || type.startsWith('[') ? [] : type.startsWith('function') ? () => {} : type.startsWith('object') || /^[a-z]+\.[A-Z]/.test(type) ? {} : type.startsWith('null') ? null : 'x';
const PROPS = { url: 'http://127.0.0.1/', id: 'x', name: 'x', tabId: 1, windowId: 1, keys: [], type: 'x', scope: 'regular' };
const run = async (where, say) => {
  for (const [name, self, f] of names(chrome, '', 0, [])) {
    if (LEFT_OUT.test(name) || /\.(addListener|removeListener|hasListener|hasListeners|connect|connectNative)$/.test(name)) continue;
    let sets = [[]], tried = 0;
    await say('call', where, name, '[]');
    while (sets.length && tried++ < 14) {
      const args = sets.shift();
      let end;
      try {
        const r = f.apply(self, args);
        end = await Promise.race([Promise.resolve(r).then((v) => 'ok ' + (JSON.stringify(v) ?? '').slice(0, 80), (e) => 'refused ' + e.message), new Promise((d) => setTimeout(d, 1500, 'no answer in 1.5 s'))]);
      } catch (e) {
        end = 'signature ' + e.message;
        const sig = /in invocation of [\w.]+\((.*?)\): /.exec(e.message), enums = /must be one of \[([^\],]+)/.exec(e.message);
        const missing = /parameter '(\w+)'(?:[^:]*): (?:.*?)Missing required property '(\w+)'/.exec(e.message), prop = /property '(\w+)': Invalid type: expected (\w+)/.exec(e.message) ?? /property '(\w+)'(): Value must be/.exec(e.message);
        const last = args.length - 1, holder = args.findIndex((a) => a && typeof a === 'object' && !Array.isArray(a));
        if (/No matching signature/.test(e.message) && sig && !args.length) {
          const all = sig[1].split(', ').filter((p) => p && !/function callback/.test(p)), need = all.filter((p) => !p.startsWith('optional '));
          const value = (p) => sample(p.replace(/^optional /, '').trim().split('|')[0]);
          sets.push(need.map(value)); if (all.length > need.length) sets.push(all.map(value));
        } else if (missing && holder >= 0) { const a = [...args]; a[holder] = { ...a[holder], [missing[2]]: PROPS[missing[2]] ?? 'x' }; sets.unshift(a); }
        else if (prop && holder >= 0) { const a = [...args]; a[holder] = { ...a[holder], [prop[1]]: enums ? enums[1].trim() : sample(prop[2] || 'string') }; sets.unshift(a); }
        else if (enums && last >= 0) { const a = [...args]; a[last] = enums[1].trim(); sets.unshift(a); }
      }
      await say('end', where, name, JSON.stringify(args, (k, v) => (typeof v === 'function' ? 'f' : v)), end);
    }
  }
  // And a listener on every event.
  const events = (o, path, depth, out) => {
    for (const k of Object.getOwnPropertyNames(o)) {
      let v; try { v = o[k]; } catch { continue; }
      if (!v || typeof v !== 'object') continue;
      if (/^on[A-Z]/.test(k) && typeof v.addListener === 'function') out.push([`${path}.${k}`, v]);
      else if (depth < 3) events(v, path ? `${path}.${k}` : k, depth + 1, out);
    }
    return out;
  };
  for (const [name, event] of events(chrome, '', 0, [])) {
    await say('call', where, name, 'listener');
    let end = 'ok';
    const f = () => {};
    try {
      try { event.addListener(f); } catch (e) { event.addListener(f, { urls: ['<all_urls>'] }); }
      await new Promise((d) => setTimeout(d, 60));
      event.removeListener(f);
    } catch (e) { end = 'refused ' + e.message; }
    await say('end', where, name, 'listener', end);
  }
  await say('over', where);
};
const say = async (...words) => (await fetch(SERVER, { method: 'POST', body: JSON.stringify(words) })).json();
if (typeof window === 'undefined') chrome.runtime.onMessage.addListener((m, s, answer) => { if (m === 'sweep') { run('worker', say).then(() => answer('over')); return true; } });
else run('page', say).then(() => chrome.runtime.sendMessage('sweep')).then(() => (document.title = 'over'));
