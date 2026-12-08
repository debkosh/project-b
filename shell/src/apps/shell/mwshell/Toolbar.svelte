<script>
  import { drag, shell } from '@/sdk/svelte.svelte.js';
  import Address from './Address.svelte';
  import Icon from './Icon.svelte';

  // The one bar: the address pill filling it, the tab count, which opens the switcher, and
  // ⋯, which opens the menu; they stay while the address is edited, so the tabs are a tap
  // away from an empty new tab too. A swipe
  // sideways along it goes to the tab before or after (onswipe, -1 or 1). For one of our
  // tabs, settings, the pill is its title and a close instead, with nothing to type (rule
  // 19); the field stays, hidden, for the next web tab. The close is onclose's, as the
  // last tab's close leaves a new tab. A swipe up along the bar at the foot opens the
  // switcher; a drag down along the bar on top reloads (onpull), as pulling the page does.
  // Held, the tab count gives New tab, New tab in group and Close this tab (onholdcount), and
  // the address Copy link, Share and Paste and go (onholdaddress); a held suggestion gives
  // the link sheet (onholdlink). While the switcher is open the bar is the Tabs page's: no
  // address, nothing to edit, the count pressed to go back to the tab, and ⋯
  // (docs/ux-guide.md, The phone).
  let { tab, count, top, sheet, onsheet, onswipe, onedit, onclose, onholdcount, onholdaddress, onholdlink, onpull = () => {}, address = $bindable() } = $props();
  let editing = $state(false);
  let start = null;
  // While the address is edited the count and ⋯ act on the press, not its release: the
  // press ends the edit, the keyboard goes, and a bar at the foot drops under the finger,
  // so the release landed on the page and the tap was lost (docs/ux-guide.md, The phone).
  // The click the release still gives is then the press's own, and is let go. At rest they
  // act on the release, as every button does, so a drag that starts on them opens nothing.
  let pressed = '';
  function pressDown(e, name) {
    pressed = '';
    if (!editing) return;
    e.preventDefault();
    pressed = name;
    // Only the release of this press: a click with no press before it, by a key, still acts.
    setTimeout(() => pressed === name && (pressed = ''), 1000);
    onsheet(sheet === name ? '' : name);
  }
  function tapped(name) {
    if (pressed === name) {
      pressed = '';
      return;
    }
    onsheet(sheet === name ? '' : name);
  }

  function down(e) {
    if (editing) return;
    start = { x: e.clientX, y: e.clientY };
  }

  // A drag, once it is one, keeps the pointer, so one that leaves the bar still ends here;
  // a tap never takes it, which would take its click from the button under it.
  function move(e) {
    if (start && !start.held && Math.hypot(e.clientX - start.x, e.clientY - start.y) > 10) {
      start.held = true;
      e.currentTarget.setPointerCapture(e.pointerId);
    }
  }

  function up(e) {
    if (!start) return;
    const dx = e.clientX - start.x;
    const dy = e.clientY - start.y;
    start = null;
    if (Math.abs(dx) > 48 && Math.abs(dx) > 2 * Math.abs(dy)) {
      // The press was a swipe, not a tap: the field mustn't take the keyboard for it.
      address.blur();
      onswipe(dx < 0 ? 1 : -1);
    } else if (Math.abs(dy) > 40 && Math.abs(dy) > 2 * Math.abs(dx)) {
      address.blur();
      if (!top && dy < 0 && sheet !== 'switcher') onsheet('switcher');
      else if (top && dy > 0 && tab.url && !tab.page) onpull();
    }
  }
</script>

<div class="toolbar" role="group" aria-label="Toolbar" class:top class:editing use:shell use:drag onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={() => (start = null)}>
  {#if sheet === 'switcher'}
    <div class="field"></div>
  {:else if tab.page}
    <div class="ours">
      <span class="title">{tab.title}</span>
      <button class="close" aria-label="Close {tab.title}" onclick={() => onclose(tab.id)}><Icon name="close" size={18} /></button>
    </div>
  {/if}
  <div class="field" class:hidden={tab.page || sheet === 'switcher'}>
    <Address bind:this={address} {tab} {top} onsite={() => onsheet('site')} onhold={onholdaddress} {onholdlink} onedit={(on) => {
      editing = on;
      onedit(on);
    }} />
  </div>
  <button class="count" class:on={sheet === 'switcher'} aria-label="Tabs" aria-haspopup="dialog" aria-expanded={sheet === 'switcher'} onpointerdown={(e) => pressDown(e, 'switcher')} onclick={() => tapped('switcher')} oncontextmenu={(e) => {
    e.preventDefault();
    onholdcount();
  }}>
    <span>{count > 99 ? ':D' : count}</span>
  </button>
  <button class="more" aria-label="Menu" aria-haspopup="dialog" aria-expanded={sheet === 'menu'} onpointerdown={(e) => pressDown(e, 'menu')} onclick={() => tapped('menu')}>
    <Icon name="more" />
  </button>
</div>

<style>
  .field {
    flex: 1;
    min-width: 0;
    display: flex;
  }

  .hidden {
    display: none;
  }

  /* Our tab's title in the pill's place, as the pill looks, its close reaching 48px. */
  .ours {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    height: 40px;
    padding: 0 6px 0 14px;
    box-sizing: border-box;
    border-radius: 20px;
    background: var(--surface);
    color: var(--text);
  }

  .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    font-size: calc(14 * var(--capped-rem) / 16);
    font-weight: 500;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .close {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    margin: -4px -6px -4px 0;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--icon);
  }

  .toolbar {
    position: relative;
    z-index: 3;
    flex: none;
    display: flex;
    align-items: center;
    gap: 4px;
    height: 48px;
    padding: 0 0 0 8px;
    box-sizing: border-box;
    background: var(--bar);
    /* The hairline drawn over the 48px row, so its 48px buttons fill it. */
    box-shadow: inset 0 1px var(--line);
    /* Every drag along the bar is the bar's own: sideways for the next tab, up for the
       switcher, down on top to reload. While the address is edited its list scrolls. */
    touch-action: none;
  }

  .toolbar.editing {
    touch-action: pan-y;
  }

  .toolbar.top {
    box-shadow: inset 0 -1px var(--line);
  }

  button {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    padding: 0;
    border: 0;
    border-radius: 24px;
    background: none;
    color: var(--icon);
  }

  button:active {
    background: var(--press);
  }

  button:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }

  .count span {
    display: grid;
    place-items: center;
    min-width: 20px;
    height: 20px;
    padding: 0 2px;
    box-sizing: border-box;
    border: 1.5px solid currentColor;
    border-radius: 5px;
    font-size: calc(11 * var(--capped-rem) / 16);
    font-weight: 600;
    line-height: 1;
  }

  /* Pressed while the Tabs page is open: the accent, the number on it. */
  .count.on span {
    border-color: var(--accent);
    background: var(--accent);
    color: var(--on-accent);
  }
</style>
