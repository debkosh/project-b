<script>
  import { paint } from '@/ui/hues.js';
  import { shell, tabLabel } from '@/sdk/svelte.svelte.js';
  import Favicon from './Favicon.svelte';
  import Icon from './Icon.svelte';
  import { groupLabel } from './groups.js';

  // The group strip, while the active tab is in a group, as Chromium's: an up arrow that
  // opens the group's sheet; its tabs as the same 36px tiles spaced evenly, the active one
  // ringed in the group's colour, so nothing moves on a switch; and + for a new tab in the
  // group. A tap on a tile goes to its tab, on the active one it does nothing, and a hold on
  // any gives its card's menu (oncard), as a hold on its card in the switcher does. The
  // active tile alone wears a small × on its corner, in the group's colour, which closes it;
  // the tile keeps its size, so still nothing moves. More tabs than fit scroll sideways, the
  // active one kept in view.
  let { group, tabs, active, onsheet, onpick, onclosetab, onnewtab, oncard } = $props();
  let strip;

  // The active tab scrolled into view.
  $effect(() => {
    active;
    strip?.querySelector('.on')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  });
</script>

<div class="strip" use:shell role="group" aria-label="Group {groupLabel(group)}" style:--group={paint(group.color)}>
  <button class="open" aria-label="Group {groupLabel(group)}" aria-haspopup="dialog" onclick={onsheet}><Icon name="up" /></button>
  <div class="tabs" role="tablist" aria-label="Tabs in the group" bind:this={strip}>
    {#each tabs as tab (tab.id)}
      <span class="slot" role="presentation">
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
        <span class="tile"><Favicon {tab} size={24} /></span>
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
  /* Every target is 48px square, Android's least for a finger. */
  .strip {
    flex: none;
    display: flex;
    align-items: center;
    height: 49px;
    padding: 0 4px;
    box-sizing: border-box;
    background: var(--bar);
    border-top: 1px solid var(--line);
  }

  /* The tiles spread evenly while they fit, an auto margin before each and after the last,
     and scroll from the first when they don't, as auto margins are then nothing. */
  .tabs {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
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

  .slot {
    position: relative;
    flex: none;
    display: flex;
    margin-left: auto;
  }

  .tabs::after {
    content: '';
    margin-left: auto;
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
