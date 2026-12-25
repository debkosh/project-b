<script>
  import { shell, state as go, tabLabel } from '@/sdk/svelte.svelte.js';
  import SoundBadge from '@/ui/SoundBadge.svelte';
  import Favicon from './Favicon.svelte';
  import Icon from './Icon.svelte';
  import Sheet from './Sheet.svelte';
  import { OVER_ALL } from '@/ui/top.js';
  import { over } from './over.js';
  import { paint, swatches } from '@/ui/hues.js';
  import { groupLabel } from './groups.js';
  import { pushEscape } from '@/ui/escape.js';

  // A group's sheet, as Chromium's: one 48px line on top, the group's colour, its name, + for
  // a new tab in it and ⋮; then its tabs. A tap on the name renames it in place, saved on
  // Enter or on leaving the field, Escape undoing it; an unnamed group reads how many tabs it
  // has, muted. ⋮ opens a small menu: Rename, Colour (gulal's seven hues in a row), Ungroup
  // and Close group, which asks first, the red only on the ask's Close. The tabs follow the
  // switcher's view (go.prefs.switcherView): 48px rows, each its tile, title and a muted ×,
  // or the switcher's cards two across. A tap on a tab goes there, its × closes it.
  let { group, tabs, ask = false, onclose, onchange, onpick, onclosetab, onnewtab, onungroup, onclosegroup } = $props();
  // What the sheet opens with: it is made again for another group.
  // svelte-ignore state_referenced_locally
  let name = $state(group.name);
  let renaming = $state(false);
  // The rename's Escape layer while the name field has the keyboard, and what takes it off.
  let unescape = null;
  // svelte-ignore state_referenced_locally
  let asking = $state(ask);
  // Where ⋮'s menu sits, from ⋮'s place on the screen, while it is open.
  let menu = $state(null);
  let more;
  const cards = $derived(go.prefs.switcherView === 'grid');

  function rename() {
    menu = null;
    name = group.name;
    renaming = true;
  }

  function save() {
    renaming = false;
    if (name.trim() !== group.name) onchange({ name: name.trim() });
  }

  function openMenu() {
    const r = more.getBoundingClientRect();
    menu = { right: window.innerWidth - r.right + 4, bottom: window.innerHeight - r.bottom };
  }

  // The menu closes on Escape or the back key before the sheet does.
  $effect(() => {
    if (menu) return pushEscape(() => (menu = null));
  });

  // As a menu does, it has the keyboard on its first row, which TalkBack then reads.
  function first(node) {
    node.querySelector('[role=menuitem]').focus({ preventScroll: true });
  }

  function focus(field) {
    field.focus();
    field.select();
  }
</script>

<Sheet label="Group" {onclose}>
  <div class="head" style:--group={paint(group.color)}>
    <span class="dot"></span>
    {#if renaming}
      <input
        class="name"
        aria-label="Group name"
        placeholder="Name"
        bind:value={name}
        use:focus
        onfocus={(e) => {
          const field = e.currentTarget;
          // Escape while typing undoes the rename and keeps the sheet: a layer over the sheet's.
          unescape = pushEscape(() => {
            name = group.name;
            field.blur();
          });
        }}
        onblur={() => {
          unescape?.();
          unescape = null;
          save();
        }}
        onkeydown={(e) => e.key === 'Enter' && e.currentTarget.blur()}
      />
    {:else}
      <button class="name" class:unnamed={!group.name} aria-label="Rename group {groupLabel(group)}" onclick={rename}>{groupLabel(group)}</button>
    {/if}
    <button class="icon" aria-label="New tab in group" onclick={onnewtab}><Icon name="plus" /></button>
    <button class="icon" aria-label="Group options" aria-haspopup="menu" aria-expanded={!!menu} bind:this={more} onclick={openMenu}><Icon name="more" /></button>
  </div>
  <div class="tabs" class:cards>
    {#each tabs as tab (tab.id)}
      <div class="row">
        <button class="go" onclick={() => onpick(tab.id)}>
          {#if cards}
            <span class="title">{tabLabel(tab)}</span>
            <span class="body">
              {#if tab.thumb}<img class="thumb" src={tab.thumb} alt="" />{:else}<Favicon {tab} size={32} />{/if}
            </span>
          {:else}
            <span class="pic"><Favicon {tab} size={24} /><SoundBadge {tab} /></span>
            <span class="title">{tabLabel(tab)}</span>
          {/if}
        </button>
        <button class="x" aria-label="Close {tabLabel(tab)}" onclick={() => onclosetab(tab.id)}><Icon name="close" size={16} /></button>
      </div>
    {/each}
  </div>
</Sheet>

{#if menu}
  <!-- A layer over the sheet, as its own: the sheet is modal, and hides all outside it. -->
  <div class="shade" data-backdrop use:shell role="presentation" onclick={() => (menu = null)}></div>
  <div class="menu" use:shell use:over use:first role="menu" aria-label="Group options" style:right="{menu.right}px" style:bottom="{menu.bottom}px">
    <button role="menuitem" onclick={rename}>Rename</button>
    <div class="label" id="group-colour">Colour</div>
    <div class="swatches" role="radiogroup" aria-labelledby="group-colour">
      {#each swatches() as c (c.color)}
        <button role="radio" aria-label={c.name} aria-checked={group.color === c.color} style:--swatch={c.paint} onclick={() => onchange({ color: c.color })}></button>
      {/each}
    </div>
    <hr />
    <button role="menuitem" onclick={onungroup}>Ungroup</button>
    {#if tabs.length === 1}
      <!-- A group of one: closing it is closing its tab, which never asks. -->
      <button role="menuitem" onclick={onclosegroup}>Close group</button>
    {:else}
      <button role="menuitem" onclick={() => { menu = null; asking = true; }}>Close group…</button>
    {/if}
  </div>
{/if}

{#if asking}
  <dialog use:over={OVER_ALL} aria-label="Close group" oncancel={(e) => { e.preventDefault(); asking = false; }}>
    <h2>Close {tabs.length} tabs?</h2>
    <div class="ask">
      <button class="text-button" onclick={() => (asking = false)}>Cancel</button>
      <button class="text-button danger" onclick={onclosegroup}>Close</button>
    </div>
  </dialog>
{/if}

<style>
  .pic {
    position: relative;
    flex: none;
    display: grid;
    --badge-surface: var(--surface);
  }

  .head {
    display: flex;
    align-items: center;
    height: 48px;
    padding: 0 4px 0 20px;
    border-bottom: 1px solid var(--line);
  }

  .dot {
    flex: none;
    width: 14px;
    height: 14px;
    margin-right: 14px;
    border-radius: 50%;
    background: var(--group);
  }

  .name {
    flex: 1;
    min-width: 0;
    height: 48px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: calc(16rem / 16);
    font-weight: 600;
    text-align: left;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  input.name {
    outline: none;
    box-shadow: inset 0 -2px 0 var(--accent);
  }

  .name.unnamed {
    color: var(--muted);
    font-weight: 500;
  }

  .icon,
  .x {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--icon);
  }

  .head .icon:first-of-type {
    color: var(--accent);
  }

  .tabs {
    display: flex;
    flex-direction: column;
  }

  /* 48px with the divider inside, as the switcher's list rows: drawn as an inset shadow, so
     the row's go and × stay 48 each way. */
  .row {
    display: flex;
    align-items: center;
    height: 48px;
    box-shadow: inset 0 -1px var(--line);
  }

  .row:last-child {
    box-shadow: none;
  }

  .go {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 14px;
    height: 100%;
    padding: 0 0 0 20px;
    border: 0;
    background: none;
    color: var(--text);
    font-size: calc(14rem / 16);
    text-align: left;
  }

  .title {
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .x {
    border-radius: 0;
    color: var(--muted);
  }

  /* Tiles: the switcher's cards, two across, each its title, × and picture. */
  .tabs.cards {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
    gap: 12px;
    padding: 12px;
  }

  .cards .row {
    position: relative;
    height: auto;
    box-shadow: none;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface);
    overflow: hidden;
  }

  .cards .row:last-child {
    border-bottom: 1px solid var(--line);
  }

  .cards .go {
    flex-direction: column;
    align-items: stretch;
    gap: 0;
    padding: 0;
  }

  .cards .title {
    display: flex;
    align-items: center;
    height: 48px;
    padding: 0 48px 0 12px;
    font-size: calc(13rem / 16);
    font-weight: 500;
  }

  .cards .body {
    aspect-ratio: 3 / 4;
    display: grid;
    place-items: center;
    margin: 0 8px 8px;
    border-radius: 8px;
    background: var(--bar);
    overflow: hidden;
  }

  .thumb {
    width: 100%;
    height: 100%;
    object-fit: cover;
    object-position: top;
  }

  .cards .x {
    position: absolute;
    top: 0;
    right: 0;
    color: var(--icon);
  }

  /* ⋮'s menu, over the sheet at ⋮'s corner. */
  .shade {
    position: fixed;
    inset: 0;
    z-index: 12;
  }

  .menu {
    position: fixed;
    z-index: 13;
    display: flex;
    flex-direction: column;
    outline: none;
    padding: 8px 0;
    border-radius: 12px;
    background: var(--surface);
    box-shadow: var(--shadow-float);
    animation: rise var(--motion) var(--ease);
  }

  .menu [role='menuitem'] {
    height: 48px;
    padding: 0 20px;
    border: 0;
    background: none;
    color: var(--text);
    font-size: calc(14rem / 16);
    text-align: left;
  }

  .menu .label {
    padding: 14px 20px 0;
    color: var(--text);
    font-size: calc(14rem / 16);
  }

  .menu hr {
    width: 100%;
    margin: 4px 0;
    border: 0;
    border-top: 1px solid var(--line);
  }

  .swatches {
    display: flex;
    padding: 0 8px;
  }

  .swatches button {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
  }

  .swatches button::after {
    content: '';
    grid-area: 1 / 1;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--swatch);
  }

  .swatches button[aria-checked='true']::after {
    box-shadow: 0 0 0 2px var(--surface), 0 0 0 4px var(--swatch);
  }

  .menu button:active,
  .go:active {
    background: var(--accent-tint);
  }

  dialog {
    outline: none;
    width: min(320px, calc(100% - 32px));
    padding: 20px;
    border: 1px solid var(--line);
    border-radius: 16px;
    background: var(--surface);
    color: var(--text);
    box-shadow: var(--shadow-float);
  }

  /* A finger's least, 48px each way, as the sheet's rows. */
  .ask button {
    min-width: 48px;
    min-height: 48px;
    padding: 0 16px;
  }

  dialog::backdrop {
    background: color-mix(in srgb, var(--bar) 70%, transparent);
  }

  h2 {
    margin: 0;
    font-size: calc(15rem / 16);
    font-weight: 600;
  }

  .ask {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  .ask .text-button {
    height: 48px;
    padding: 0 16px;
    border-radius: 8px;
  }

  button:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }

  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(8px);
    }
  }
</style>
