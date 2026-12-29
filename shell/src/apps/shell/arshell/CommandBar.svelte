<script>
  import { activeTab, chooseSuggestion, send, shell, state as go, suggest, tabLabel } from '@/sdk/svelte.svelte.js';
  import Favicon from './Favicon.svelte';
  import ActionRow from '@/ui/ActionRow.svelte';
  import Icon from './Icon.svelte';
  import * as g from './arshell.svelte.js';

  // The Command Bar: one field for where to go and what to do. It finds open tabs in every
  // Space, actions by name (a leading / lists only them), the history, and the address or
  // search typed: Go's one list of suggestions. Opened on the address (Cmd+L, the address bar, a new empty tab), Enter
  // takes the active tab there; opened empty (Open Command Bar), it opens a new tab in the
  // Space. Cmd+Enter opens it in a split beside the active tab instead. Up and Down choose,
  // as do Shift+Tab and Tab; Escape or a press outside closes.
  let { close } = $props();
  const bar = g.ui.bar;
  // Over a new tab with a scene behind it, the picture isn't greyed.
  const clear = $derived(bar.mode === 'address' && !bar.text && !!go.prefs.background?.scene);

  // A press outside closes the bar. On a new tab's Background button it does that button's work
  // too: the bar opens with every new tab, so it would always take a second press.
  function outside(e) {
    if (e.target !== e.currentTarget) return;
    const button = document.elementsFromPoint(e.clientX, e.clientY).find((n) => n.matches('.ui-background-open'));
    close();
    button?.click();
  }
  let input;
  // The bar's bottom edge in the window, as it grows and shrinks with its results: a new
  // tab's sections start under it (Panes.svelte).
  function edge(node) {
    const set = () => (g.ui.barBottom = node.getBoundingClientRect().bottom);
    const sizes = new ResizeObserver(set);
    sizes.observe(node);
    return { destroy: () => (sizes.disconnect(), (g.ui.barBottom = 0)) };
  }
  let text = $state(bar.text);
  let chosen = $state(0);
  // Go's list for what is typed: rows of the address, the search, tabs, history and actions.
  let list = $state([]);
  let asked = 0;

  const query = $derived(text.trim());
  const sections = { address: 'Open', search: 'Search', tab: 'Tabs', history: 'History', action: 'Actions' };
  const kinds = { address: 'go', search: 'go', tab: 'tab', history: 'visit', action: 'action' };

  // With nothing typed, the other tabs of this Space; once something is, Go's one list,
  // which every field that takes an address draws (docs/daily-driver.md).
  const rows = $derived.by(() => {
    if (query === '' || query === '/') {
      return g
        .tabsIn(g.spaceId())
        .filter((t) => t.id !== go.active)
        .slice(0, 6)
        .map((t) => ({ kind: 'tab', section: 'Tabs', tab: t, label: tabLabel(t), detail: t.page ? '' : g.hostOf(t.url), row: { kind: 'tab', tab: t.id } }));
    }
    // Curve's own order: words look among the tabs, history and actions first, so the
    // search Go puts first goes last when anything else matched, the actions just before it.
    const isAction = (r) => r.kind === 'action';
    const rest = list.slice(1);
    const ordered = rest.length && list[0].kind === 'search' ? [...rest.filter((r) => !isAction(r)), ...rest.filter(isAction), list[0]] : list;
    return ordered.map((r) => ({
      kind: kinds[r.kind],
      section: sections[r.kind],
      row: r,
      url: r.url,
      // A tab of another window isn't among this window's: it shows without its icon.
      tab: r.kind === 'tab' ? go.tabs.find((t) => t.id === r.tab) || { id: r.tab, url: r.url, title: r.title } : null,
      label: r.kind === 'search' ? `Search for "${r.title}"` : r.title,
      detail: r.kind === 'search' || r.kind === 'address' ? '' : r.detail,
    }));
  });

  $effect(() => {
    if (chosen >= rows.length) chosen = Math.max(0, rows.length - 1);
  });

  function oninput() {
    bar.typed = true;
    chosen = 0;
    list = [];
    // A leading / lists only actions.
    if (query.startsWith('/')) {
      if (query.length > 1) suggest(++asked, query.slice(1), ['action']);
    } else if (query) suggest(++asked, query);
  }

  // Go runs the row, except where Curve places it itself: beside the active tab in a split,
  // or as a new tab in the Space shown.
  function run(row, aside) {
    if (!row) {
      // Enter before Go's list has come: what was typed goes as it is, and Go reads it as
      // an address or a search.
      if (!query || query.startsWith('/')) return;
      if (aside && activeTab(go).id) g.openInSplit(query);
      else if (bar.mode === 'address' && activeTab(go).id) send({ t: 'navigate', text: query, typed: true });
      else send({ t: 'newTab', workspace: g.spaceId(), text: query, typed: true });
      close();
      return;
    }
    const r = row.row;
    if (r.kind === 'tab' || r.kind === 'action') chooseSuggestion(r);
    else if (aside && activeTab(go).id) g.openInSplit(r.url);
    else if (bar.mode === 'address' && activeTab(go).id) chooseSuggestion(r);
    else send({ t: 'newTab', workspace: g.spaceId(), text: r.url, typed: r.typed });
    close();
  }

  function onkeydown(e) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp' || e.key === 'Tab') {
      e.preventDefault();
      const down = e.key === 'Tab' ? !e.shiftKey : e.key === 'ArrowDown';
      if (rows.length) chosen = (chosen + (down ? 1 : -1) + rows.length) % rows.length;
    } else if (e.key === 'Enter') {
      e.preventDefault();
      run(rows[chosen], e.metaKey || e.ctrlKey);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      close();
    }
  }

  // What the window asks of the bar: to take the keyboard, with what it holds selected,
  // and the history Go found.
  export function focus() {
    input?.focus();
    input?.select();
  }

  // The keyboard again, after a drag had it, with the caret where it was.
  export const back = () => input?.focus();

  export function suggestions(m) {
    if (m.id === asked) list = m.items || [];
  }

  const icons = { tab: 'tab', action: 'bolt', visit: 'clock', go: 'globe' };
  // The hints' keys as the platform writes them: ↩ everywhere, as PC keyboards print it too;
  // the Mac's ⌘ and ⎋, Ctrl and Esc elsewhere.
  const mac = $derived(go.platform === 'mac');
</script>

<!-- Over the pages only: the sidebar stays in reach, and a press there closes the bar, or a
     click where the press may lift a tab. So does the bar that stands for it, as high as
     TopBar.svelte has it. -->
<div class="scrim" class:clear use:shell role="presentation" style:left={g.win.hidden ? 0 : g.sidebarWidth() + 4 + 'px'} style:top={g.win.hidden ? (mac ? '48px' : '36px') : 0} onpointerdown={outside}>
  <div class="bar" role="dialog" aria-label="Command Bar" use:edge>
    <div class="input">
      <Icon name="search" size={18} />
      <input
        bind:this={input}
        bind:value={text}
        role="combobox"
        aria-label="Address"
        aria-expanded={rows.length > 0}
        aria-controls="rows"
        aria-autocomplete="list"
        aria-activedescendant={rows.length ? `row-${chosen}` : undefined}
        placeholder={bar.mode === 'new' ? 'Search, enter an address, or find a tab' : 'Search or enter an address'}
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        {oninput}
        {onkeydown}
      />
    </div>
    {#if rows.length}
      <ul id="rows" role="listbox" aria-label="Results" onmousedown={(e) => e.preventDefault()}>
        {#each rows as row, i (i)}
          {#if i === 0 || rows[i - 1].section !== row.section}
            <li class="section" role="presentation">{row.section}</li>
          {/if}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <li id="row-{i}" role="option" aria-selected={i === chosen} class:chosen={i === chosen} onmouseenter={() => (chosen = i)} onclick={(e) => run(row, e.metaKey || e.ctrlKey)}>
            {#if row.kind === 'action'}
              <ActionRow row={row.row} tag={false} />
            {:else}
              {#if row.kind === 'tab'}<Favicon tab={row.tab} />{:else}<span class="icon"><Icon name={icons[row.kind]} /></span>{/if}
              <span class="label">{row.label}</span>
              {#if row.detail}<span class="detail">{row.detail}</span>{/if}
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
    <div class="hints"><span>↩ Go</span><span>{mac ? '⌘↩' : 'Ctrl+↩'} Open in Split</span><span>/ Actions</span><span>{mac ? '⎋' : 'Esc'} Close</span></div>
  </div>
</div>

<style>
  .scrim {
    position: fixed;
    inset: 0;
    background: var(--g-scrim);
  }

  .scrim.clear {
    background: none;
  }

  /* Out of sight while a tab is dragged, for the boxes over the page alone. Not closed, and
     still laid out, so that what is typed, the caret and the chosen row are kept. */
  :global([data-tab-drag]) .scrim {
    opacity: 0;
    pointer-events: none;
  }

  .bar {
    position: absolute;
    top: 112px;
    left: 50%;
    width: min(640px, calc(100% - 32px));
    transform: translateX(-50%);
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--surface);
    color: var(--text);
    box-shadow: var(--g-float-shadow);
    overflow: hidden;
  }

  .input {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 52px;
    padding: 0 16px;
    color: var(--muted);
  }

  input {
    flex: 1;
    min-width: 0;
    height: 100%;
    padding: 0;
    border: 0;
    outline: none;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: 18px;
  }

  ul {
    margin: 0;
    padding: 4px 8px 8px;
    list-style: none;
    border-top: 1px solid var(--line);
  }

  .section {
    padding: 8px 8px 4px;
    color: var(--muted);
    font-size: 12px;
    font-weight: 500;
  }

  [role='option'] {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 36px;
    padding: 0 8px;
    border-radius: 6px;
    white-space: nowrap;
  }

  .chosen {
    background: var(--accent-tint);
  }

  .icon {
    display: grid;
    place-items: center;
    width: 16px;
    color: var(--icon);
  }

  .label {
    flex: none;
    max-width: 60%;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .detail {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--muted);
    font-size: 12px;
    text-align: right;
  }

  .hints {
    display: flex;
    gap: 16px;
    height: 32px;
    align-items: center;
    padding: 0 16px;
    border-top: 1px solid var(--line);
    color: var(--muted);
    font-size: 12px;
  }
</style>
