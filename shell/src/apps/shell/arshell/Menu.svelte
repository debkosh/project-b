<script>
  import { keyLabel, shell, state as go } from '@/sdk/svelte.svelte.js';
  import * as g from './arshell.svelte.js';
  import Icon from './Icon.svelte';

  // A menu at a point, over a cover that takes every other press and closes it: {x, y,
  // label, items}, or {anchor, ...} to open under or over an element. Up and Down move,
  // Enter chooses, Escape closes. An item with items of its own shows them in the menu's place,
  // under a row that goes back, as Escape does then. One with checked, true or false, is on or off, and
  // one with from, the name of the extension it is from, shows its icon, or its first letter,
  // at the end. A press on a page goes to the page, not the cover, so the
  // shell losing the keyboard closes it too.
  let { menu } = $props();
  let box = $state();
  let left = $state(0);
  let top = $state(0);
  const items = $derived(menu.items);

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
    box.querySelectorAll('[role^=menuitem]')[menu.at ?? 0]?.focus();
  });

  function choose(item) {
    if (item.disabled) return;
    if (item.items) {
      const back = { ...menu, at: items.filter((i) => !i.separator).indexOf(item) };
      g.ui.menu = { ...menu, label: item.label, back, at: 1, items: [{ label: item.label, back: true, run: () => (g.ui.menu = back) }, ...item.items] };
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
    const all = [...box.querySelectorAll('[role^=menuitem]')];
    const i = all.indexOf(document.activeElement);
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      all[(i + (e.key === 'ArrowDown' ? 1 : -1) + all.length) % all.length]?.focus();
    } else if (e.key === 'Escape') {
      if (menu.back) {
        e.stopPropagation(); // the window's Escape closes the menu (App.svelte)
        g.ui.menu = menu.back;
      } else dismiss();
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
      <button role={item.checked === undefined ? 'menuitem' : 'menuitemcheckbox'} aria-checked={item.checked} class="item" disabled={item.disabled} aria-disabled={item.disabled ? 'true' : undefined} aria-haspopup={item.items ? 'menu' : undefined} title={item.from} aria-label={item.from && item.from !== item.label ? `${item.label}, ${item.from}` : undefined} onclick={() => choose(item)}>
        {#if item.back}<Icon name="back" size={14} />{/if}
        <span>{item.label}</span>
        {#if item.icon}<img src={item.icon} alt="" width="16" height="16" />{:else if item.from}<span class="letter" aria-hidden="true">{item.from.slice(0, 1).toUpperCase()}</span>{/if}
        {#if key}<span class="key">{key}</span>{:else if item.items}<Icon name="chevronRight" size={14} />{:else if item.checked}<Icon name="check" size={14} />{/if}
      </button>
    {/if}
  {/each}
</div>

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

  .item span:not(.key, .letter) {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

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
