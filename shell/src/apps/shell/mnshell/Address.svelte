<script>
  import PasswordKey from './PasswordKey.svelte';
  import { addressOf, shownAddress, shownParts } from '@/names.js';
  import { focusPage, send, shell, state as app } from '@/sdk/svelte.svelte.js';
  import ActionRow from '@/ui/ActionRow.svelte';
  import AddressShown from '@/ui/AddressShown.svelte';
  import { chooseSuggestion, enterRuns, pageKinds, pageRows, suggest } from '@/sdk/suggest.js';
  import { openSiteSettings, siteMark } from '@/sdk/sites.js';

  // The address field: url, the active tab's address, until something is typed in it.
  // Typing asks Go for suggestions, listed in a panel under it: Up and Down choose one,
  // Enter or a click goes. Escape puts the address back and gives the page the keyboard.
  // tab is the active tab: on a web page, a button at the field's end opens its site's
  // settings, and says when the page is a dangerous site's or isn't secure.
  let { url, tab } = $props();
  const site = $derived(/^https?:\/\//.test(tab?.url || ''));
  const marked = $derived(siteMark(tab));
  let input;
  // Whether the field holds what was typed since it took the keyboard.
  let edited = $state(false);
  let text = $state('');
  let items = $state([]);
  let chosen = $state(-1);
  // The row Enter takes, where that isn't plain from the field; the arrows go on from it.
  const active = $derived(enterRuns(items, chosen) ? 0 : chosen);
  // What was typed, which Up and Down come back to past either end of the list.
  let typed = '';
  // The id of the last suggest sent: only its answer is listed.
  let asked = 0;
  // The ask whose answer has an action first, which Enter runs. pageRows hides a search that
  // goes first, so the first row on screen doesn't say.
  let named = 0;

  const open = $derived(items.length > 0);
  let focused = $state(false);
  // A site's address at rest, while the field holds it untouched, shows through AddressShown:
  // whole, its host in full ink and the rest muted, or the site's name alone as a setting has
  // it (docs/ux-guide.md, "The address at rest").
  const parts = $derived(!focused && !edited && url && text === shownAddress(url) ? shownParts(url, !!app.prefs.addressSiteOnly) : null);

  $effect(() => {
    if (!edited) text = shownAddress(url);
  });

  function close() {
    items = [];
    chosen = -1;
    asked++;
  }

  function oninput() {
    edited = true;
    typed = text;
    chosen = -1;
    if (text.trim() === '') close();
    else suggest(++asked, text, pageKinds);
  }

  function move(by) {
    const next = active + by;
    chosen = next >= 0 && next < items.length ? next : -1;
    text = items[chosen]?.kind === 'history' ? items[chosen].url : typed;
  }

  function onkeydown(e) {
    if (open && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
      e.preventDefault();
      move(e.key === 'ArrowDown' ? 1 : -1);
    } else if (e.key === 'Enter') {
      go(items[chosen] || (named === asked && items[0]));
    } else if (e.key === 'Escape') {
      leave();
    }
  }

  // go takes a row, or with none what the field says: on Enter the row chosen, or an action that
  // goes first in the list for what is typed now.
  function go(row) {
    if (!row && text.trim() === '') return;
    if (row && row.kind !== 'history') chooseSuggestion(row);
    else send({ t: 'navigate', text: addressOf(row ? row.url : text.trim(), url), typed: true });
    leave();
  }

  // The field lets the keyboard go to the page, and shows the address again.
  function leave() {
    input.blur();
    focusPage();
  }

  // What the shell asks of the field: to take the keyboard, with what it holds selected,
  // and to let it go.
  export function focus() {
    input.focus();
    input.select();
  }

  export function blur() {
    input.blur();
  }

  export function suggestions(m) {
    if (m.id !== asked) return;
    items = pageRows(m.items);
    named = m.items[0]?.kind === 'action' ? m.id : 0;
    chosen = -1;
  }
</script>

<div class="address" class:site>
  <input
    bind:this={input}
    bind:value={text}
    role="combobox"
    placeholder="Search or enter address"
    aria-label="Address"
    aria-expanded={open}
    aria-controls="suggestions"
    aria-autocomplete="list"
    aria-activedescendant={active >= 0 ? `suggestion-${active}` : undefined}
    autocomplete="off"
    autocapitalize="off"
    spellcheck="false"
    {oninput}
    {onkeydown}
    class:shown={!!parts}
    onfocus={() => (focused = true)}
    onblur={() => {
      focused = false;
      edited = false;
      close();
    }}
  />
  {#if parts}
    <AddressShown {parts} />
  {/if}
  {#if site}
    <span class="tools">
      <PasswordKey {tab} editing={focused} />
      <button class="words settings" class:insecure={!!marked} aria-label={marked ? `${marked} · Site settings` : 'Site settings'} title={tab.danger ? 'Dangerous · Site settings' : tab.connectionNote || 'Site settings'} onmousedown={(e) => e.preventDefault()} onclick={() => openSiteSettings()}>{marked || 'Site'}</button>
    </span>
  {/if}
  {#if open}
    <!-- The keyboard stays in the field, which chooses with Up and Down: a press on the
         list doesn't take it. -->
    <ul id="suggestions" role="listbox" aria-label="Suggestions" use:shell onmousedown={(e) => e.preventDefault()}>
      {#each items as item, i (item.action || item.url)}
        <!-- svelte-ignore a11y_click_events_have_key_events a11y_interactive_supports_focus -->
        <li id="suggestion-{i}" role="option" aria-selected={i === active} class:chosen={i === active} onmouseenter={() => (chosen = i)} onclick={() => go(item)}>
          {#if item.kind === 'action'}
            <ActionRow row={item} />
          {:else}
            <span class="title">{item.title || item.url}</span>
            {#if item.title}<span class="url">{item.kind === 'search' ? item.detail : item.url}</span>{/if}
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .address {
    position: relative;
    flex: 1;
    min-width: 0;
    margin: 0 6px;
  }

  input {
    display: block;
    width: 100%;
    height: 28px;
    padding: 0 10px;
    box-sizing: border-box;
    border: 1px solid var(--line);
    border-radius: 0;
    outline: none;
    background: var(--surface);
    color: var(--text);
    font: 12px var(--mono);
  }

  /* At rest, the address drawn over the field, inside its hairline and padding, hides the
     field's own text. */
  .address :global(.address-shown) {
    height: 28px;
    padding: 1px 11px;
    box-sizing: border-box;
    font: 12px var(--mono);
    color: var(--text);
  }
  .site :global(.address-shown) {
    padding-right: 97px;
  }
  input.shown {
    color: transparent;
  }

  /* The site's settings: words at the field's end, inside its hairline. */
  /* At the field's end: the word for a password waiting to be saved, then Site. */
  .tools {
    position: absolute;
    top: 0;
    right: 0;
    display: flex;
  }

  .address:has(:global([data-password-key], [data-site-passwords-key])) input {
    padding-right: 230px;
  }

  .settings {
    font: 12px var(--mono);
    color: var(--muted);
  }

  .site input {
    padding-right: 96px;
  }

  .settings.insecure {
    color: var(--danger);
  }

  input:focus {
    border-color: var(--accent);
  }

  /* A plain panel under the field, as wide as it, over what is below. */
  ul {
    position: absolute;
    top: 100%;
    left: 0;
    right: 0;
    margin: 0;
    padding: 0;
    list-style: none;
    background: var(--surface);
    border: 1px solid var(--line);
    border-top: 0;
  }

  li {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 32px;
    padding: 0 10px;
    white-space: nowrap;
  }

  li.chosen {
    background: var(--accent-tint);
  }

  .title {
    flex: none;
    max-width: 60%;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .url {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--muted);
    font: 12px var(--mono);
  }
</style>
