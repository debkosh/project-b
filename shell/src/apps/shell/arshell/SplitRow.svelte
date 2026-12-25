<script>
  import { send, state, tabLabel } from '@/sdk/svelte.svelte.js';
  import { drawing, rowOf } from '@/sdk/splits.js';
  import { soundWords } from '@/sdk/sound.js';
  import { namesTip } from '@/ui/namesTip.js';
  import { narrowPart } from '@/ui/narrowPart.js';
  import SoundBadge from '@/ui/SoundBadge.svelte';
  import { asleepWords, tipOf } from '@/sdk/sleep.js';
  import SoundMark from '@/ui/SoundMark.svelte';
  import Favicon from './Favicon.svelte';
  import Icon from './Icon.svelte';
  import { tabMenu } from './menus.js';
  import * as g from './arshell.svelte.js';

  // A split in the sidebar (docs/split-view.md): one row, a small drawing of how its pages
  // lie and a part for each. Two keep their names; from three the active one does, or the
  // first, and the rest are icons, as many as the sidebar's width leaves room for, the last
  // then saying how many more. One that plays has the sound's mark after its name, or a badge
  // where it is an icon or narrow. A press on a part shows the split with that page the active
  // one. depth indents it in a folder.
  let { split, tabs, depth = 0 } = $props();
  const on = $derived(tabs.some((t) => t.id === state.active));
  // The row's own room, less its drawing and 72px of the name after its icon, at 26px an icon;
  // one icon and how many more at the least.
  const icons = $derived(Math.max(2, Math.floor((g.sidebarWidth() - 16 - depth * 20 - 32 - 100) / 26)));
  const row = $derived(rowOf(tabs, state.active, icons));
  const panes = $derived(drawing(split.root, 14, 12, 1.5));
  const activate = (t) => send({ t: 'activateTab', id: t.id });

  function menu(e, t) {
    e.preventDefault();
    g.ui.menu = { x: e.clientX, y: e.clientY, label: tabLabel(t), items: tabMenu(t) };
  }
</script>

<div class="split" class:on data-split={split.id} role="presentation" style:margin-left="{depth * 20}px">
  <svg class="drawing" width="14" height="12" viewBox="0 0 14 12" fill="currentColor" aria-hidden="true">
    {#each panes as p (p.tab)}<rect x={p.x} y={p.y} width={p.w} height={p.h} rx="1" opacity={p.tab === row.named ? 1 : 0.45} />{/each}
  </svg>
  {#each row.parts as p (p.tab.id)}
    {@const label = tabLabel(p.tab)}
    <div
      use:narrowPart
      class="part"
      class:named={p.named}
      class:active={p.tab.id === state.active}
      role="tab"
      tabindex="0"
      data-tab={p.tab.id}
      aria-selected={p.tab.id === state.active}
      aria-label="{label}, in a split{asleepWords(p.tab)}{soundWords(p.tab)}"
      title={tipOf(p.tab, label)}
      onclick={() => activate(p.tab)}
      onkeydown={(e) => e.key === 'Enter' && e.target === e.currentTarget && activate(p.tab)}
      onauxclick={(e) => e.button === 1 && g.closeTab(p.tab)}
      oncontextmenu={(e) => menu(e, p.tab)}
    >
      <span class="icon"><Favicon tab={p.tab} /><SoundBadge tab={p.tab} narrow={p.named} inside={tabs.length > 4} /></span>
      {#if p.named}
        <span class="label">{label}</span>
        <SoundMark tab={p.tab} />
        <button class="g-icon x" aria-label="Close {label}" title="Close" onclick={(e) => (e.stopPropagation(), g.closeTab(p.tab))}><Icon name="close" size={12} /></button>
      {/if}
    </div>
  {/each}
  {#if row.more.length}
    <button class="more" use:namesTip={row.more.map(tabLabel)} aria-label="{row.more.length} more in this split: {row.more.map(tabLabel).join(', ')}" onclick={() => activate(row.more[0])}>+{row.more.length}</button>
  {/if}
</div>

<style>
  .split {
    flex: none;
    display: flex;
    align-items: center;
    gap: 2px;
    height: 32px;
    padding: 0 2px 0 8px;
    border-radius: 8px;
    box-shadow: inset 0 0 0 1px var(--g-line);
  }

  .split.on {
    background: var(--g-row-active);
    box-shadow: none;
    color: var(--g-active-ink);
  }

  .drawing {
    flex: none;
    margin-right: 4px;
    color: var(--g-icon);
  }

  .part {
    flex: none;
    width: 24px;
    height: 28px;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: 6px;
    white-space: nowrap;
  }

  .part.named {
    flex: 1 1 0;
    width: auto;
    min-width: 24px;
    justify-content: flex-start;
    gap: 6px;
    padding: 0 4px;
  }

  .part:hover {
    background: var(--g-row-hover);
  }

  .part.active {
    background: var(--accent-soft);
    font-weight: 600;
  }

  .icon {
    position: relative;
    flex: none;
    display: grid;
  }

  /* The badge for the mark's button. */
  .part:global([data-narrow]) :global(.sound-mark) {
    display: none;
  }

  .part:global([data-narrow]) :global(.sound-badge.narrow) {
    display: grid;
  }

  .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .x {
    width: 20px;
    height: 20px;
    color: inherit;
  }

  .part:not(:hover, :focus-within) .x {
    display: none;
  }

  .more {
    flex: none;
    height: 28px;
    padding: 0 4px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: inherit;
    font: inherit;
  }

  .more:hover {
    background: var(--g-row-hover);
  }
</style>
