<script>
  import { keyLabel, shell, state as go } from '@/sdk/svelte.svelte.js';
  import { tick } from 'svelte';
  import * as g from './arshell.svelte.js';
  import Icon from './Icon.svelte';

  // A menu at a point, over a cover that takes every other press and closes it: {x, y,
  // label, items}, or {anchor, ...} to open under or over an element. Up and Down move,
  // Enter chooses, Escape closes. An
  // item with items opens a submenu beside it: after a moment under the pointer, on a press,
  // or with Right; Left or Escape closes that alone. One with checked, true or false, is on or off, and
  // one with from, the name of the extension it is from, shows its icon, or its first letter,
  // at the end. A press on a page goes to the page, not the cover, so the
  // shell losing the keyboard closes it too.
  let { menu } = $props();
  let box = $state();
  let left = $state(0);
  let top = $state(0);
  const items = $derived(menu.items);
  // The submenu open, by its item's place, and where it shows.
  let open = $state(-1);
  let sub = $state();
  let subLeft = $state(0);
  let subTop = $state(0);
  let hover = 0;

  const entries = (el) => [...(el?.querySelectorAll('[role^=menuitem]:not([disabled])') || [])];

  // openSub shows item i's submenu to its right, or to its left at the window's edge.
  async function openSub(i, focus) {
    clearTimeout(hover);
    open = i;
    await tick();
    if (!sub) return;
    const row = box.children[i].getBoundingClientRect();
    const right = row.right + 4;
    subLeft = right + sub.offsetWidth > innerWidth - 8 ? Math.max(8, row.left - 4 - sub.offsetWidth) : right;
    subTop = Math.max(8, Math.min(row.top - 5, innerHeight - sub.offsetHeight - 8));
    if (focus) entries(sub)[0]?.focus();
  }

  function closeSub() {
    clearTimeout(hover);
    if (open < 0) return;
    box.children[open].focus();
    open = -1;
  }

  // The pointer on row i opens its submenu, or closes another's, after a moment, so it can
  // cross other rows on its way to the one open.
  function over(i) {
    clearTimeout(hover);
    if (i !== open) hover = setTimeout(() => (items[i].items ? openSub(i) : (open = -1)), 150);
  }

  $effect(() => () => clearTimeout(hover));

  $effect(() => {
    const w = box.offsetWidth;
    const h = box.offsetHeight;
    let x = menu.x;
    let y = menu.y;
    if (menu.anchor) {
      const r = menu.anchor.getBoundingClientRect();
      x = r.left;
      y = r.bottom + 4 + h > innerHeight ? r.top - 4 - h : r.bottom + 4;
    }
    left = Math.max(8, Math.min(x, innerWidth - w - 8));
    top = Math.max(8, Math.min(y, innerHeight - h - 8));
    box.querySelector('[role^=menuitem]')?.focus();
  });

  function choose(item, i) {
    if (item.disabled) return;
    if (item.items) {
      openSub(i, true);
      return;
    }
    g.ui.menu = null;
    item.run();
  }

  // Gone without a choice: the cover pressed, or Escape. A page's menu tells Go.
  function dismiss() {
    const m = menu;
    g.ui.menu = null;
    m.onclose?.();
  }

  function onkeydown(e) {
    const inSub = !!sub?.contains(document.activeElement);
    const all = entries(inSub ? sub : box);
    const i = all.indexOf(document.activeElement);
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      if (!inSub) open = -1;
      all[(i + (e.key === 'ArrowDown' ? 1 : -1) + all.length) % all.length]?.focus();
    } else if (e.key === 'ArrowRight' && !inSub) {
      const at = [...box.children].indexOf(document.activeElement);
      if (items[at]?.items) openSub(at, true);
    } else if ((e.key === 'ArrowLeft' || e.key === 'Escape') && open >= 0) {
      e.stopPropagation(); // the window's Escape closes the menu (App.svelte)
      closeSub();
    } else if (e.key === 'Escape') {
      dismiss();
    }
  }
</script>

<svelte:window onblur={dismiss} />
<div class="cover" use:shell role="presentation" onpointerdown={dismiss} oncontextmenu={(e) => e.preventDefault()}></div>
<div bind:this={box} class="menu" use:shell role="menu" aria-label={menu.label} tabindex="-1" style:left="{left}px" style:top="{top}px" {onkeydown}>
  {#each items as item, i (i)}
    {#if item.separator}
      <div class="sep" role="separator"></div>
    {:else}
      {@const key = item.action ? keyLabel(go, item.action) : ''}
      <button role={item.checked === undefined ? 'menuitem' : 'menuitemcheckbox'} aria-checked={item.checked} class="item" class:open={i === open} disabled={item.disabled} aria-disabled={item.disabled ? 'true' : undefined} aria-haspopup={item.items ? 'menu' : undefined} aria-expanded={item.items ? i === open : undefined} title={item.from} aria-label={item.from && item.from !== item.label ? `${item.label}, ${item.from}` : undefined} onclick={() => choose(item, i)} onpointerenter={() => over(i)}>
        <span>{item.label}</span>
        {#if item.icon}<img src={item.icon} alt="" width="16" height="16" />{:else if item.from}<span class="letter" aria-hidden="true">{item.from.slice(0, 1).toUpperCase()}</span>{/if}
        {#if key}<span class="key">{key}</span>{/if}
        {#if item.items}<Icon name="chevronRight" />{/if}
        {#if item.checked}<Icon name="check" size={14} />{/if}
      </button>
    {/if}
  {/each}
</div>
{#if items[open]?.items}
  <div bind:this={sub} class="menu sub" use:shell role="menu" aria-label={items[open].label} tabindex="-1" style:left="{subLeft}px" style:top="{subTop}px" {onkeydown} onpointerenter={() => clearTimeout(hover)}>
    {#each items[open].items as item, i (i)}
      {#if item.separator}
        <div class="sep" role="separator"></div>
      {:else}
        <button role={item.checked === undefined ? 'menuitem' : 'menuitemcheckbox'} aria-checked={item.checked} class="item" disabled={item.disabled} aria-disabled={item.disabled ? 'true' : undefined} onclick={() => choose(item, i)}>
          <span>{item.label}</span>
          {#if item.checked}<Icon name="check" size={14} />{/if}
        </button>
      {/if}
    {/each}
  </div>
{/if}

<style>
  .cover {
    position: fixed;
    inset: 0;
  }

  .menu {
    position: fixed;
    min-width: 200px;
    max-width: 320px;
    max-height: calc(100vh - 16px);
    overflow-y: auto;
    box-sizing: border-box;
    padding: 4px;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--surface);
    color: var(--text);
    box-shadow: var(--shadow-float);
    outline: none;
  }

  .item {
    display: flex;
    align-items: center;
    gap: 16px;
    width: 100%;
    height: 28px;
    padding: 0 8px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    white-space: nowrap;
  }

  .item span:first-child {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .sub {
    min-width: 120px;
  }

  .item.open,
  .item:hover,
  .item:focus-visible {
    outline: none;
    background: var(--accent-tint);
  }

  .key {
    color: var(--muted);
    font-size: 12px;
  }

  .letter {
    display: grid;
    flex: none;
    place-items: center;
    width: 16px;
    height: 16px;
    border-radius: 4px;
    background: var(--accent-fill);
    color: var(--on-accent);
    font-size: 10px;
    font-weight: 600;
  }

  .sep {
    height: 1px;
    margin: 4px 8px;
    background: var(--line);
  }

  /* A separator first, last, or after another isn't drawn. */
  .sep:first-child,
  .sep:last-child,
  .sep + .sep {
    display: none;
  }

  .item:disabled {
    opacity: 0.5;
    cursor: default;
  }
</style>
