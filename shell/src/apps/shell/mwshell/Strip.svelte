<script>
  import { flip } from 'svelte/animate';
  import { paint } from '@/ui/hues.js';
  import { motionMs } from '@/ui/motion.js';
  import { swipeAway } from '@/ui/swipeAway.js';
  import { shell, tabLabel } from '@/sdk/svelte.svelte.js';
  import SoundBadge from '@/ui/SoundBadge.svelte';
  import Favicon from './Favicon.svelte';
  import Icon from './Icon.svelte';
  import { groupLabel } from './groups.js';

  // The group strip, while the active tab is in a group, as Chromium's: an up arrow that
  // opens the group's sheet; its tabs as the same 36px tiles from the left, 4px apart, the
  // active one ringed in the group's colour, so nothing moves on a switch, and a new tab's
  // tile goes at the end, so nothing moves as one opens either; and + for a new tab in the
  // group, at the far right. A tap on a tile goes to its tab, on the active one it does
  // nothing, and a hold on any gives its card's menu (oncard), as a hold on its card in the
  // switcher does. Any tile swiped up closes its tab (docs/ux-guide.md, "The phone"); the
  // active tile also wears a small × on its corner, in the group's colour, which closes it,
  // for whoever doesn't know the swipe; the tile keeps its size. More tabs than fit scroll
  // sideways, the active one kept in view.
  let { group, tabs, active, onsheet, onpick, onclosetab, onnewtab, oncard } = $props();
  let strip;

  // A tile swiped up (swipeAway: its slop, its fling, sideways left to the strip's scroll):
  // past the slop it leaves the strip for the browser's top layer, as a lifted switcher card
  // does, so the strip's scroll doesn't cut it off, and rides up over the page with the
  // finger, an empty slot holding its place. Past half its height, 18px, it is armed, its
  // picture at half. Let go armed, or flung, it slides up and fades and its tab closes, the
  // tiles after it easing left into its place (animate:flip); short, it eases back. With
  // reduced motion swipeAway draws nothing and closes on the lift past 18px.
  function swipeUp(el, id) {
    let place = null;
    let lifted = 0;
    const raise = () => {
      if (place) return;
      const r = el.getBoundingClientRect();
      place = document.createElement('span');
      place.className = 'place';
      place.style.width = `${r.width}px`;
      el.before(place);
      Object.assign(el.style, { left: `${r.left}px`, top: `${r.top}px` });
      el.popover = 'manual';
      el.showPopover();
    };
    const lower = () => {
      if (!place) return;
      el.popover = null;
      Object.assign(el.style, { left: '', top: '', transform: '', transition: '', opacity: '' });
      el.classList.remove('armed');
      place.remove();
      place = null;
    };
    const to = (y, opacity, then) => {
      const ms = motionMs(el);
      el.style.transition = ms ? `transform var(--motion) var(--ease), opacity var(--motion) var(--ease)` : '';
      el.style.transform = y ? `translateY(${y}px)` : '';
      if (opacity !== undefined) el.style.opacity = String(opacity);
      setTimeout(then, ms);
    };
    // After a drag the click that follows mustn't go to the tile's tab.
    const eat = (c) => c.stopImmediatePropagation();
    const action = swipeAway(el, {
      ways: ['up'],
      follow: false,
      reach: () => 18,
      held: (on, moved) => {
        if (on || !moved) return;
        el.addEventListener('click', eat, { capture: true, once: true });
        setTimeout(() => el.removeEventListener('click', eat, { capture: true }), 300);
      },
      progress: (way, d) => {
        raise();
        lifted = Math.max(0, d);
        el.style.transition = '';
        el.style.transform = `translateY(${-lifted}px)`;
      },
      armed: (way, on) => el.classList.toggle('armed', on),
      back: () => to(0, undefined, lower),
      close: () => {
        if (!place || !motionMs(el)) {
          lower();
          onclosetab(id);
          return;
        }
        to(-(lifted + el.offsetHeight + 24), 0, () => {
          // Kept out of sight until the tab's tile goes, so it doesn't flash back.
          place?.remove();
          place = null;
          onclosetab(id);
        });
      },
    });
    return {
      destroy() {
        action.destroy();
        lower();
      },
    };
  }

  // The active tile scrolled into view, the tile alone: its × reaches 10px past its slot,
  // and six tiles on a 411px phone fit but for that, so the strip mustn't scroll for it, or
  // the tiles shift as the sixth tab opens (ux, 2026-12-22). A tap there is +'s, never the ×'s.
  $effect(() => {
    active;
    const tile = strip?.querySelector('.on');
    if (!tile) return;
    const s = strip.getBoundingClientRect();
    const t = tile.getBoundingClientRect();
    if (t.left < s.left) strip.scrollLeft -= s.left - t.left;
    else if (t.right > s.right) strip.scrollLeft += t.right - s.right;
  });
</script>

<div class="strip ui-behind" use:shell role="group" aria-label="Group {groupLabel(group)}" style:--group={paint(group.color)}>
  <button class="open" aria-label="Group {groupLabel(group)}" aria-haspopup="dialog" onclick={onsheet}><Icon name="up" /></button>
  <div class="tabs" role="tablist" aria-label="Tabs in the group" bind:this={strip}>
    {#each tabs as tab (tab.id)}
      <span class="slot" role="presentation" use:swipeUp={tab.id} animate:flip={{ duration: (d) => (strip ? motionMs(strip) : 0) }}>
      <!-- Each tile is a tab, as the shells' contract has every tab (role=tab, data-tab,
           aria-selected); the badge is its sibling, never inside it. -->
      <button
        class="tab"
        class:on={tab.id === active}
        role="tab"
        data-tab={tab.id}
        aria-label={tab.id === active ? tabLabel(tab) : `Go to ${tabLabel(tab)}`}
        aria-selected={tab.id === active}
        onclick={() => tab.id !== active && onpick(tab.id)}
        oncontextmenu={(e) => {
          e.preventDefault();
          oncard(tab.id);
        }}
      >
        <span class="tile"><span class="pic"><Favicon {tab} size={24} /><SoundBadge {tab} /></span></span>
      </button>
      {#if tab.id === active}
        <!-- A 32 by 20px target over the ring's corner, smaller than the rule's 48 so the tile
             keeps its size: ux's call, so the shell's check lets this one through. It stops
             short of the tile's centre, so a tap on the tile never closes it. -->
        <button class="x" data-badge aria-label="Close {tabLabel(tab)}" onclick={() => onclosetab(tab.id)}><i><Icon name="close" size={10} /></i></button>
      {/if}
      </span>
    {/each}
  </div>
  <button class="add" aria-label="New tab in group" onclick={onnewtab}><Icon name="plus" /></button>
</div>

<style>
  .pic {
    position: relative;
    display: grid;
  }

  /* Every target is 48px square, Android's least for a finger. */
  .strip {
    flex: none;
    display: flex;
    align-items: center;
    height: 49px;
    /* 4px at the end alone, + over the toolbar's ⋮: on a 411px phone 4px at each end left the
       tiles 307px, and six need 308, so the sixth tab scrolled them all (ux, 2026-12-22). */
    padding: 0 4px 0 0;
    box-sizing: border-box;
    background: var(--bar);
    border-top: 1px solid var(--line);
  }

  /* The tiles from the left, 4px apart, so a new one goes at the end and nothing moves; past
     what fits they scroll. The active tile's × reaches 10px past its slot, short of the next
     tile's picture, 6px into its slot. */
  .tabs {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 4px;
    height: 100%;
    overflow-x: auto;
    scrollbar-width: none;
  }

  button {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    padding: 0;
    border: 0;
    border-radius: 12px;
    background: none;
    color: var(--icon);
  }

  /* Sideways is the strip's scroll; up is the tile's own (swipeUp). */
  .slot {
    position: relative;
    flex: none;
    display: flex;
    touch-action: pan-x;
  }

  /* Swiped up, the tile is a popover in the top layer, over the page: none of a popover's own
     box, at the place it left, and its picture at half once letting go would close it. */
  .slot:popover-open {
    position: fixed;
    inset: auto;
    margin: 0;
    padding: 0;
    border: 0;
    overflow: visible;
    background: none;
    color: inherit;
  }

  .tabs :global(.place) {
    flex: none;
    height: 48px;
  }

  .tile {
    transition: opacity 100ms;
  }

  .slot:global(.armed) .tile {
    opacity: 0.5;
  }

  /* The badge: a 14px circle in the group's colour, a white × on it, half over the ring's
     top-right corner, in a target 32px wide and 20 tall that reaches 10px past the slot into
     the gap after it, so it stays above the tile's centre (ux). */
  .x {
    position: absolute;
    top: 0;
    left: 26px;
    z-index: 1;
    width: 32px;
    height: 20px;
    place-items: start start;
    padding: 1px 0 0 7px;
    box-sizing: border-box;
  }

  .x i {
    display: grid;
    place-items: center;
    width: 14px;
    height: 14px;
    border-radius: 50%;
    background: var(--group);
    color: #fff;
  }

  .x :global(svg) {
    stroke-width: 3;
  }

  .tile {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    box-sizing: border-box;
    border-radius: 8px;
  }

  /* The active tile ringed in the group's colour: the same size, so nothing moves. */
  .tab.on .tile {
    box-shadow: inset 0 0 0 1.5px var(--group);
  }

  button:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }
</style>
