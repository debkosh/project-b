<script>
  import { drag, isNewTab, page, send, shell, state as go } from '@/sdk/svelte.svelte.js';
  import { place, roomOf, shifted, shownRoot, sizeSplit } from '@/sdk/splits.js';
  import NewTabSections from '@/ui/NewTabSections.svelte';
  import * as g from './arshell.svelte.js';
  import FindBar from './FindBar.svelte';
  import InstallApp from '@/ui/InstallApp.svelte';
  import Leaving from '@/ui/Leaving.svelte';
  import PageDialog from './PageDialog.svelte';
  import PageNotice from './PageNotice.svelte';
  import Prompt from './Prompt.svelte';

  // The pages: the active tab as a card inset in the frame, or the tabs of its split where
  // @/sdk/splits.js places them, 8px apart, the active one ringed in the accent; a press in a pane's page makes
  // it the active one, as Go does by itself. The frame round them is
  // painted in strips, so nothing is painted where a page shows; four corner pieces round
  // each card. The band over the cards drags the window. hidden: the sidebar is hidden,
  // so the cards keep the frame's 8px on every side. The cards' corners are concentric
  // with the window's: its radius less the 8px inset (18 on macOS 26), and the design
  // system's 8 where the window has square corners, as in full screen.
  let { hidden, find = $bindable() } = $props();

  const radius = $derived(Math.max(go.cornerRadius - 8, 8));

  const tabOf = (id) => go.tabs.find((t) => t.id === id);
  const root = $derived(shownRoot(go));
  const split = $derived(g.splitOf(go.active));

  // A divider being dragged: its node's sizes are the shell's until Go has them. held.root is
  // Go's tree when it was let go, so a new one from Go, whatever it says, ends it.
  let held = $state.raw(null);
  const drawn = $derived.by(() => {
    if (!held || held.root !== root) return root;
    const sized = (n) => (n.parts ? { ...n, parts: n.parts.map(sized), sizes: n === held.node ? held.sizes : n.sizes } : n);
    return sized(root);
  });
  const placed = $derived(place(drawn, g.gap));
  // The pages in the order of their tabs' ids, so one that moves keeps its element.
  const cards = $derived([...placed.panes].sort((a, b) => a.tab - b.tab));
  let row = $state();

  // divider is the one drawn for what is dragged, whose node is a copy while it is held.
  function grab(e, k) {
    if (e.button !== 0) return;
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    const { node, i } = place(root, g.gap).dividers[k];
    const { width, height } = row.getBoundingClientRect();
    held = { root, node, i, sizes: node.sizes, room: roomOf(root, node, width, height, g.gap), x: e.clientX, y: e.clientY, split: split.id };
  }

  function move(e) {
    if (!held || held.done) return;
    const px = held.node.dir === 'row' ? e.clientX - held.x : e.clientY - held.y;
    held = { ...held, sizes: shifted(held.node, held.node.sizes, held.i, px, held.room, g.gap) };
  }

  function release() {
    if (!held || held.done) return;
    if (held.root !== root || held.sizes === held.node.sizes) {
      held = null;
      return;
    }
    sizeSplit(held.split, drawn);
    held = { ...held, done: true };
  }

  // top keeps a new tab's backdrop's top edge in the window as --top, for its sections to
  // start under the command bar.
  function top(node) {
    const set = () => node.style.setProperty('--top', node.getBoundingClientRect().top + 'px');
    const sizes = new ResizeObserver(set);
    sizes.observe(node);
    set();
    return { destroy: () => sizes.disconnect() };
  }
</script>

<section class="panes" class:full={hidden} style:--card-radius="{radius}px">
  <div class="band top" use:drag></div>
  <div class="middle">
    {#if hidden}<div class="band side"></div>{/if}
    <div class="room" bind:this={row}>
    {#each placed.dividers as d, k (k)}
      <div class="gap {d.dir}" style:left={d.style.left} style:top={d.style.top} style:width={d.style.width} style:height={d.style.height} use:shell role="separator" aria-orientation={d.dir === 'row' ? 'vertical' : 'horizontal'} aria-label="Resize" onpointerdown={(e) => grab(e, k)} onpointermove={move} onpointerup={release} onpointercancel={release}></div>
    {/each}
    {#each cards as { tab: id, style } (id)}
      <div class="card" data-page={id} style:left={style.left} style:top={style.top} style:width={style.width} style:height={style.height} class:focused={cards.length > 1 && id === go.active}>
        <main use:page={id}></main>
        <!-- Go's notice over a page that has nothing to show. A new tab loads nothing, so no
             page shows here: the new tab's sections, on the surface, 24px under the command
             bar's bottom edge while it is open, moving as the bar grows and shrinks
             (docs/design-system.md). A press on it makes its card active, as a press in a
             page does. -->
        {#if tabOf(id)?.notice}
          <PageNotice tab={tabOf(id)} />
        {:else if isNewTab(tabOf(id))}
          <div class="blank" use:shell use:top style:--bar-bottom="{g.ui.barBottom}px" role="presentation" onpointerdown={() => id !== go.active && send({ t: 'activateTab', id })}><NewTabSections tab={id} /></div>
        {/if}
        <PageDialog tab={id} />
        <InstallApp tab={id} />
        <Prompt tab={id} />
        {#if id === go.active}<Leaving />{/if}
        {#if id === go.active}<FindBar bind:this={find} />{/if}
        <span class="corner tl"></span><span class="corner tr"></span><span class="corner bl"></span><span class="corner br"></span>
        <span class="ring"></span>
      </div>
    {/each}
    </div>
    <div class="band side"></div>
  </div>
  <div class="band bottom"></div>
</section>

<style>
  .panes {
    --leaving-scrim: var(--g-scrim);
    --leaving-radius: 12px;
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .band {
    flex: none;
    background: var(--g-frame);
  }

  .band.top,
  .band.bottom {
    height: 8px;
  }

  .band.side {
    width: 8px;
  }

  .middle {
    flex: 1;
    min-height: 0;
    display: flex;
  }

  .room {
    position: relative;
    flex: 1;
    min-width: 0;
  }

  .gap {
    position: absolute;
    background: var(--g-frame);
  }

  .gap.row {
    cursor: col-resize;
  }

  .gap.column {
    cursor: row-resize;
  }

  .card {
    position: absolute;
    display: flex;
  }

  main {
    flex: 1;
  }

  .blank {
    position: absolute;
    inset: 0;
    display: flex;
    justify-content: center;
    align-items: flex-start;
    /* Under the command bar while it is open, so both show: its bottom edge in the window
       less this card's top. */
    padding-top: max(48px, 16vh, calc(var(--bar-bottom, 0px) - var(--top, 0px) + 24px));
    box-sizing: border-box;
    overflow-y: auto;
    background: var(--surface);
  }

  /* The corners, in the frame's colour, cut round on the page's side. */
  .corner {
    position: absolute;
    width: var(--card-radius);
    height: var(--card-radius);
    pointer-events: none;
  }

  .tl {
    top: 0;
    left: 0;
    background: radial-gradient(circle at 100% 100%, transparent calc(var(--card-radius) - 0.5px), var(--g-frame) var(--card-radius));
  }

  .tr {
    top: 0;
    right: 0;
    background: radial-gradient(circle at 0 100%, transparent calc(var(--card-radius) - 0.5px), var(--g-frame) var(--card-radius));
  }

  .bl {
    bottom: 0;
    left: 0;
    background: radial-gradient(circle at 100% 0, transparent calc(var(--card-radius) - 0.5px), var(--g-frame) var(--card-radius));
  }

  .br {
    bottom: 0;
    right: 0;
    background: radial-gradient(circle at 0 0, transparent calc(var(--card-radius) - 0.5px), var(--g-frame) var(--card-radius));
  }

  /* A hairline round the card, drawn outside the page, on the frame. */
  .ring {
    position: absolute;
    inset: 0;
    border-radius: var(--card-radius);
    box-shadow: 0 0 0 1px var(--g-line);
    pointer-events: none;
  }

  .focused .ring {
    box-shadow: 0 0 0 2px var(--accent);
  }

</style>
