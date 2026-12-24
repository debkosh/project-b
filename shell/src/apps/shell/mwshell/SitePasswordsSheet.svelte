<script>
import { hostName } from '@/names.js';
  import { tick, untrack } from 'svelte';
  import { send, state as go } from '@/sdk/svelte.svelte.js';
  import { pushEscape } from '@/ui/escape.js';
  import { PASSWORD_WHY as WHY } from '@/ui/passwordWhy.js';
  import Icon from './Icon.svelte';
  import Sheet from './Sheet.svelte';

  // The site's saved passwords on a phone (docs/password-autofill.md, "The key, its panel and
  // editing"), from the site sheet's Passwords row: the shell's sheet, with a row per login
  // and Show, Copy and Edit at its end, and Manage passwords… at its foot. It behaves as
  // Standard's panel does (SitePasswordsPanel.vue), with the same messages: Go lists the
  // logins with no password; Show brings a password to its row until it is hidden, the sheet
  // closes, or the device's check that showed it holds no more; Copy never brings it here;
  // Edit turns one row at a time into its Username and Password, and the back key, as
  // Escape, is its Cancel first. The sheet's opening and closing tell Go, which ends the
  // check. Nothing here fills the page.
  let { tab, onclose } = $props();
  const id = untrack(() => tab.id);

  // The list Go sent for this tab, asked for anew as the sheet opens.
  const list = $derived(go.sitePasswordsList?.tab === id ? go.sitePasswordsList : null);
  const site = $derived.by(() => {
    if (list) return list.site;
    try {
      return hostName(tab.url);
    } catch {
      return '';
    }
  });
  // A login saved for another host of the site says which: a long host keeps its two ends.
  const short = (host) => (host.length > 24 ? `${host.slice(0, 9)}…${host.slice(-14)}` : host);
  const who = (l) => l.username || site;

  // What a row shows of itself: its password, while shown, and a line that answers the last
  // press, "Password copied" or why a password didn't open.
  let shown = $state({});
  let said = $state({});
  const show = (l) => (shown[l.id] ? delete shown[l.id] : send({ t: 'sitePasswordShow', tab: id, login: l.id }));
  const copy = (l) => send({ t: 'sitePasswordCopy', tab: id, login: l.id });
  const saidFor = {};
  function say(login, text, bad) {
    said[login] = { text, bad };
    clearTimeout(saidFor[login]);
    if (!bad) saidFor[login] = setTimeout(() => delete said[login], 2000);
  }

  // The row being edited, {id, username, password}, or null. Its back key is Cancel.
  let editing = $state(null);
  let popEdit = null;
  let body = $state();
  const edit = (l) => send({ t: 'sitePasswordEdit', tab: id, login: l.id });
  function stopEditing() {
    editing = null;
    popEdit?.();
    popEdit = null;
  }
  function saveEdit(e) {
    e.preventDefault();
    if (editing.password) send({ t: 'sitePasswordSave', tab: id, login: editing.id, username: editing.username, password: editing.password });
  }

  // A password shown goes back to dots, and a row being edited closes unsaved, when the check
  // that opened it holds no more.
  function hideShown() {
    for (const login of Object.keys(shown)) delete shown[login];
    stopEditing();
  }
  let heldFor = 0;
  function heldUntil(ms) {
    clearTimeout(heldFor);
    if (ms) heldFor = setTimeout(hideShown, Math.max(0, ms - Date.now()));
  }

  function manage() {
    send({ t: 'passwordsManage' });
    onclose();
  }

  $effect(() =>
    untrack(() => {
      go.sitePasswordsList = null;
      go.sitePasswordAnswer = null;
      send({ t: 'sitePasswordsList', tab: id });
      return () => {
        popEdit?.();
        Object.values(saidFor).forEach(clearTimeout);
        clearTimeout(heldFor);
        go.sitePasswordAnswer = null;
        send({ t: 'sitePasswordsClosed' });
      };
    }),
  );

  // Go's answers, to this window alone. A check the person said no to says nothing.
  $effect(() => {
    const m = go.sitePasswordAnswer;
    if (!m) return;
    untrack(() => {
      if (m.heldUntil !== undefined) heldUntil(m.heldUntil);
      if (m.error) {
        // A name another login has, or no password, leaves the row open to be put right.
        if (m.t === 'sitePasswordSaved' && m.error !== 'taken' && m.error !== 'empty') stopEditing();
        if (m.error !== 'denied') say(m.id, WHY[m.error] || WHY.failed, true);
      } else if (m.t === 'sitePasswordEditing') {
        delete said[m.id];
        delete shown[m.id];
        stopEditing();
        editing = { id: m.id, username: m.username, password: m.password };
        popEdit = pushEscape(stopEditing);
        tick().then(() => body?.querySelector('.edit input')?.focus());
      } else if (m.t === 'sitePasswordSaved') {
        stopEditing();
        say(m.id, 'Saved', false);
      } else if (m.t === 'sitePasswordShown') {
        delete said[m.id];
        shown[m.id] = m.password;
      } else {
        say(m.id, 'Password copied', false);
      }
    });
  });
</script>

<Sheet label="Passwords for {site}" {onclose}>
  <div bind:this={body}>
    <div class="head">
      <h2>Passwords for {site}</h2>
      {#if list?.check}<p>Showing or copying one asks for your screen lock.</p>{/if}
    </div>
    {#if list}
      {#each list.logins as l (l.id)}
        {#if editing?.id === l.id}
          <form class="edit" aria-label="Edit {who(l)}" onsubmit={saveEdit}>
            <label class="field">
              <span>Username</span>
              <input bind:value={editing.username} type="text" spellcheck="false" autocapitalize="off" autocorrect="off" autocomplete="off" enterkeyhint="next" />
            </label>
            <label class="field">
              <span>Password</span>
              <input bind:value={editing.password} class="mono" type="text" spellcheck="false" autocapitalize="off" autocorrect="off" autocomplete="off" enterkeyhint="done" />
            </label>
            {#if said[l.id]}<span class="said" class:err={said[l.id].bad} role="status">{said[l.id].text}</span>{/if}
            <div class="buttons">
              <button type="button" class="outlined" onclick={stopEditing}>Cancel</button>
              <button type="submit" class="primary" disabled={!editing.password}>Save</button>
            </div>
          </form>
        {:else}
          <div class="row">
            <span class="who">
              <span class="name" class:none={!l.username}>{l.username || 'No username'}</span>
              {#if shown[l.id]}<span class="secret">{shown[l.id]}</span>{:else}<span class="dots" aria-hidden="true">••••••••••</span>{/if}
              {#if l.savedFor}<span class="small name">saved for {short(l.savedFor)}</span>{/if}
              {#if said[l.id]}<span class="said" class:err={said[l.id].bad} role="status">{said[l.id].text}</span>{/if}
            </span>
            <button type="button" class="icon" aria-label="{shown[l.id] ? 'Hide' : 'Show'} the password for {who(l)}" aria-pressed={!!shown[l.id]} onclick={() => show(l)}>
              <Icon name={shown[l.id] ? 'eyeOff' : 'eye'} />
            </button>
            <button type="button" class="icon" aria-label="Copy the password for {who(l)}" onclick={() => copy(l)}>
              <Icon name="copy" />
            </button>
            <button type="button" class="icon" aria-label="Edit {who(l)}" onclick={() => edit(l)}>
              <Icon name="edit" />
            </button>
          </div>
        {/if}
      {/each}
    {/if}
  </div>
  {#snippet foot()}
    <div class="foot">
      <button type="button" class="manage" onclick={manage}>Manage passwords…</button>
    </div>
  {/snippet}
</Sheet>

<style>
  .head {
    padding: 4px 20px 8px;
  }

  h2 {
    margin: 0;
    font-size: calc(16rem / 16);
    font-weight: 600;
    overflow-wrap: anywhere;
  }

  .head p {
    margin: 2px 0 0;
    font-size: calc(13rem / 16);
    color: var(--muted);
  }

  /* A login: who it is, cut short before its three 44px buttons, then Show, Copy and Edit. */
  .row {
    display: flex;
    align-items: center;
    min-height: 56px;
    padding: 0 8px 0 20px;
  }

  .who {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: calc(15rem / 16);
  }

  .none,
  .dots,
  .small {
    color: var(--muted);
  }

  .dots {
    font-size: calc(12rem / 16);
    letter-spacing: 1px;
  }

  .small {
    font-size: calc(13rem / 16);
  }

  /* The password, once shown, under its username: every character told apart, wrapped. */
  .secret {
    overflow-wrap: anywhere;
    user-select: text;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: calc(14rem / 16);
  }

  .said {
    font-size: calc(13rem / 16);
    color: var(--muted);
  }

  .said.err {
    color: var(--danger);
  }

  .icon {
    flex: none;
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    padding: 0;
    border: 0;
    border-radius: 10px;
    background: none;
    color: var(--icon);
  }

  .icon:active {
    background: var(--accent-tint);
  }

  /* A row being edited: its two fields, then Cancel and Save, on a tint, as on the desktop. */
  .edit {
    display: flex;
    flex-direction: column;
    gap: 10px;
    margin: 4px 12px;
    padding: 12px;
    border-radius: 12px;
    background: var(--accent-tint);
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .field span {
    font-size: calc(13rem / 16);
    color: var(--muted);
  }

  .field input {
    height: 48px;
    box-sizing: border-box;
    padding: 0 12px;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--surface);
    color: var(--text);
    font: inherit;
    font-size: calc(15rem / 16);
  }

  .field input.mono {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  }

  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  .buttons button {
    min-height: 48px;
    padding: 0 18px;
    border: 0;
    border-radius: 10px;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: calc(15rem / 16);
  }

  .buttons .outlined {
    border: 1px solid var(--line);
  }

  .buttons .primary {
    background: var(--accent-fill);
    color: var(--on-accent);
    font-weight: 600;
  }

  .buttons .primary:disabled {
    opacity: 0.5;
  }

  .foot {
    padding: 4px 8px 0;
  }

  .manage {
    min-height: 48px;
    padding: 0 12px;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    font-size: calc(15rem / 16);
  }
</style>
