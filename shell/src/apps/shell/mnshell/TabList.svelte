<script>
  import { tabInView } from '@/ui/tabInView.js';
  import Tab from './Tab.svelte';

  // The tabs in Go's order, in a strip that scrolls: sideways in the tab bar, where a wheel
  // turns it too, and down in the side list. The active tab is kept in view (ui/tabInView.js).
  let { tabs, active, vertical = false } = $props();
  let strip;

  function wheel(e) {
    if (!vertical && Math.abs(e.deltaY) > Math.abs(e.deltaX)) strip.scrollLeft += e.deltaY;
  }
</script>

<div
  bind:this={strip}
  use:tabInView
  class={vertical ? 'list' : 'tabs'}
  role="tablist"
  aria-label="Tabs"
  aria-orientation={vertical ? 'vertical' : 'horizontal'}
  onwheel={wheel}
>
  {#each tabs as tab (tab.id)}
    <Tab {tab} selected={tab.id === active} />
  {/each}
</div>

<style>
  .tabs,
  .list {
    position: relative;
    scrollbar-width: none;
  }

  /* Each tab 200px wide until they no longer fit, then narrower, down to 96px, and then
     the strip scrolls. A hairline before the first. */
  .tabs {
    display: flex;
    align-items: flex-start;
    flex: 0 1 auto;
    min-width: 0;
    height: 31px;
    overflow: auto hidden;
    border-left: 1px solid var(--line);
  }

  .list {
    flex: 1;
    min-height: 0;
    overflow: hidden auto;
  }
</style>
