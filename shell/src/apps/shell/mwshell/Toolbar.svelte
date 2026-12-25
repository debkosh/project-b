<script>
  import { drag, shell } from '@/sdk/svelte.svelte.js';
  import { hostName } from '@/names.js';
  import { swipeAway } from '@/ui/swipeAway.js';
  import { motionMs } from '@/ui/motion.js';
  import Address from './Address.svelte';
  import Icon from './Icon.svelte';
  import TabsField from './TabsField.svelte';

  // The one bar: the address pill filling it, + for a new tab (onnewtab), the tab count,
  // which opens the switcher, and ⋯, which opens the menu. The count and ⋯ stay while the
  // address is edited, so the tabs are a tap away from an empty new tab too; + goes, giving
  // the field its width, as editing is itself where a new page starts. A swipe
  // sideways along it goes to the tab before or after (onswipe, -1 or 1). For one of our
  // tabs, settings, the pill is its title and a close instead, with nothing to type (rule
  // 19); the field stays, hidden, for the next web tab. The close is onclose's, as the
  // last tab's close leaves a new tab. A swipe up along the bar at the foot opens the
  // switcher; a drag down along the bar on top reloads (onpull), as pulling the page does.
  // Held, the tab count gives New tab, New tab in group and Close this tab (onholdcount), and
  // the rest of the bar Paste and go and what goes with it (onhold); a held suggestion gives
  // the link sheet (onholdlink). While the switcher is open the bar is the Tabs page's: a
  // field that filters its cards and opens what is typed in a new tab (TabsField.svelte), with
  // New tab filled beside it, the count pressed to go back to the tab, and ⋯
  // (docs/ux-guide.md, The phone).
  let { tab, count, top, sheet, onsheet, onswipe, beside = () => null, onedit, onclose, onholdcount, onhold, onholdlink, onnewtab, onentertabs, onopentyped, onpull = () => {}, address = $bindable(), tabsField = $bindable(), query = $bindable(), typing = $bindable(), covered = $bindable() } = $props();
  let editing = $state(false);
  const tabs = $derived(sheet === 'switcher');
  // Either field has the keyboard.
  const busy = $derived(editing || typing);
  // While a field is typed in the count and ⋯ act on the press, not its release: the
  // press ends the edit, the keyboard goes, and a bar at the foot drops under the finger,
  // so the release landed on the page and the tap was lost (docs/ux-guide.md, The phone).
  // The click the release still gives is then let go, wherever it lands: what the press opened
  // is under the finger by then, and the click closed it again or took its row. At rest they
  // act on the release, as every button does, so a drag that starts on them opens nothing.
  function pressDown(e, name) {
    if (!busy) return;
    e.preventDefault();
    letGo();
    onsheet(sheet === name ? '' : name);
  }
  function letGo() {
    const over = new AbortController();
    const on = (type, f) => window.addEventListener(type, f, { capture: true, signal: over.signal });
    const done = () => over.abort();
    on('click', (e) => {
      e.preventDefault();
      e.stopPropagation();
      done();
    });
    // A release that gives no click, as a long press's, must not cost the next press its own.
    on('pointerup', () => setTimeout(done, 300));
    on('pointercancel', done);
    on('pointerdown', done);
  }
  const tapped = (name) => onsheet(sheet === name ? '' : name);

  // The bar's three drags show how far they have gone (docs/ux-guide.md, "Swipes and drags"),
  // through swipeAway with follow off: sideways, the pill's content goes with the finger and
  // the next tab's name comes in from that side, armed at 48px; up, at the foot, the bar
  // rises, a third as fast past 40px, and the count is pressed once armed there; down, on
  // top, a reload chip comes from under the bar at half the finger's speed, its ring closing
  // by 40px, and filled with the accent once armed. Let go armed: the switch, the switcher
  // or the reload; short, each eases back. A tab that has none that way follows a third as
  // fast and never arms.
  const ARM_SIDE = 48;
  const ARM_PULL = 40;
  let side = $state(0);
  let lift = $state(0);
  let pull = $state(0);
  let lit = $state('');
  let easing = $state(false);
  let spinning = $state(false);
  // While a switch slides: the way, -1 or 1, and the tab it leaves, to clear once it has.
  let switching = $state(0);
  let leaving = 0;
  let bar;
  let slideWidth = $state(0);
  const by = () => (side < 0 ? 1 : -1);
  const incoming = $derived(side ? beside(by()) : switching ? beside(switching) : null);
  // Gone, as when the bar moves to the other edge while the reload chip turns: no wait.
  const ms = () => (bar ? motionMs(bar) : 0);
  // Whether the field was being edited as the press began: a mouse's press on the pill focuses
  // the field at once, and the drag it starts is still a swipe, as a finger's is.
  let editedAtPress = $state(false);
  const ways = $derived(editedAtPress ? [] : ['sideways', ...(top ? (tab.url && !tab.page ? ['down'] : []) : !tabs ? ['up'] : [])]);

  function nameOf(t) {
    if (t.page || !t.url) return t.title || 'New tab';
    try {
      return hostName(t.url);
    } catch {
      return t.title || t.url;
    }
  }

  function ease(then) {
    easing = true;
    setTimeout(() => {
      easing = false;
      then?.();
    }, ms());
  }

  function progress(way, d) {
    if (way === 'sideways') side = beside(d < 0 ? 1 : -1) ? d : d / 3;
    else if (way === 'up') lift = Math.max(0, d);
    else pull = Math.max(0, d);
  }

  // Sideways with no tab that way it never arms.
  function armed(way, on) {
    lit = on && (way !== 'sideways' || beside(by())) ? way : '';
  }

  function back() {
    lit = '';
    ease();
    side = lift = pull = 0;
  }

  // Let go short: the press was a drag, not a tap, and a mouse's press on the pill focused the
  // field at once; it mustn't keep the keyboard, nor the next press be taken for editing.
  function short() {
    address.blur();
    back();
  }

  function close(way, d) {
    // The press was a swipe, not a tap: the field mustn't take the keyboard for it.
    address.blur();
    if (way === 'sideways') {
      const to = d < 0 ? 1 : -1;
      if (!beside(to)) return back();
      switching = to;
      leaving = tab.id;
      side = 0;
      lit = '';
      if (!ms()) {
        onswipe(to);
        return;
      }
      ease(() => onswipe(to));
      // Should the tab not change, as when it went meanwhile.
      setTimeout(() => (switching = 0), 1000);
    } else if (way === 'up') {
      onsheet('switcher');
      back();
    } else {
      // The ring stays closed while its icon turns once, then the chip goes back up.
      onpull();
      if (!ms()) return back();
      spinning = true;
      setTimeout(() => {
        spinning = false;
        back();
      }, 3 * ms());
    }
  }

  // The new tab's own content has come: the slide is over.
  $effect(() => {
    if (switching && tab.id !== leaving) switching = 0;
  });

  const ring = 2 * Math.PI * 13;
</script>

<div class="toolbar ui-behind" role="group" aria-label="Toolbar" class:top class:tabs class:editing={busy || (tabs && query)} class:easing bind:this={bar} use:shell use:drag use:swipeAway={{ ways, follow: false, reach: (way) => (way === 'sideways' ? ARM_SIDE : ARM_PULL), progress, armed, back: short, close, held: (on) => on && (editedAtPress = busy) }} style:transform={lift ? `translateY(${-(Math.min(lift, ARM_PULL) + Math.max(0, lift - ARM_PULL) / 3)}px)` : undefined}>
  <div class="slide" class:sliding={side || switching} bind:clientWidth={slideWidth}>
  <div class="moving" class:armed={lit === 'sideways'} class:out={switching} style:transform={switching ? `translateX(${switching > 0 ? -100 : 100}%)` : side ? `translateX(${side}px)` : undefined}>
  {#if tabs}
    <TabsField bind:this={tabsField} bind:query bind:typing bind:covered {top} onenter={onentertabs} onopen={onopentyped} {onhold} />
  {:else if tab.page}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="ours" oncontextmenu={(e) => {
      e.preventDefault();
      onhold();
    }}>
      <span class="title">{tab.title}</span>
      <button class="close" aria-label="Close {tab.title}" onclick={() => onclose(tab.id)}><span class="chip-close"><Icon name="close" size={22} /></span></button>
    </div>
  {/if}
  <div class="field" class:hidden={tab.page || tabs}>
    <Address bind:this={address} {tab} {top} onsite={() => onsheet('site')} {onhold} {onholdlink} onedit={(on) => {
      editing = on;
      onedit(on);
    }} />
  </div>
  </div>
  {#if incoming}
    <span class="incoming" class:armed={lit === 'sideways' || switching} style:opacity={switching ? 1 : Math.min(1, Math.abs(side) / ARM_SIDE)} style:transform={switching ? 'translateX(0)' : side < 0 ? `translateX(${slideWidth + side}px)` : `translateX(calc(-100% + ${side}px))`}>{nameOf(incoming)}</span>
  {/if}
  </div>
  {#if !busy}
    <button class="new" aria-label="New tab" onclick={onnewtab}><span class:filled={tabs}><Icon name="plus" /></span></button>
  {/if}
  <button class="count" class:on={sheet === 'switcher' || lit === 'up'} aria-label="Tabs" aria-haspopup="dialog" aria-expanded={sheet === 'switcher'} onpointerdown={(e) => pressDown(e, 'switcher')} onclick={() => tapped('switcher')} oncontextmenu={(e) => {
    e.preventDefault();
    onholdcount();
  }}>
    <span>{count > 99 ? ':D' : count}</span>
  </button>
  <button class="more" aria-label="Menu" aria-haspopup="dialog" aria-expanded={sheet === 'menu'} onpointerdown={(e) => pressDown(e, 'menu')} onclick={() => tapped('menu')}>
    <Icon name="more" />
  </button>
  {#if top}
    <div class="pull" aria-hidden="true">
      <span class="chip" class:armed={lit === 'down'} class:spinning class:gone={!pull} style:transform="translate(-50%, {Math.min(pull / 2, 48) - 32}px)">
        <svg viewBox="0 0 32 32" width="32" height="32"><circle cx="16" cy="16" r="13" fill="none" stroke="currentColor" stroke-width="2" stroke-dasharray={ring} stroke-dashoffset={ring * (1 - Math.min(1, pull / ARM_PULL))} transform="rotate(-90 16 16)" /></svg>
        <i><Icon name="reload" size={18} /></i>
      </span>
    </div>
  {/if}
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
    margin: -4px -10px -4px 0;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--text);
  }

  /* A round chip, 3px inside the pill all round, so the close is seen at a glance. */
  .chip-close {
    display: grid;
    place-items: center;
    width: 34px;
    height: 34px;
    border-radius: 50%;
    background: var(--press);
  }

  button.close:active {
    background: none;
  }

  .close:active .chip-close {
    background: var(--line);
  }

  .new span {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 50%;
  }

  /* On the Tabs page New tab is the thing to do: filled with the accent. */
  .new .filled {
    background: var(--accent-fill);
    color: var(--on-accent);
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

  /* Over the Tabs page, which the field's rows lie on. */
  .toolbar.tabs {
    z-index: 5;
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
    border-color: var(--accent-fill);
    background: var(--accent-fill);
    color: var(--on-accent);
  }
  /* The pill's content, which a swipe sideways moves, and the next tab's name coming in. */
  .slide {
    position: relative;
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    align-self: stretch;
    overflow: hidden;
  }

  /* Sliding, what leaves fades out over the frame's last 16px and what comes fades in, so the
     pill reads as sliding out of view, not cut square. */
  .slide.sliding {
    mask-image: linear-gradient(to right, transparent, #000 16px, #000 calc(100% - 16px), transparent);
  }

  /* Editing, nothing slides, and the address's suggestions open out of it, over the page. */
  .editing .slide {
    overflow: visible;
  }

  .moving {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    transition: opacity 100ms;
  }

  .moving.armed,
  .moving.out {
    opacity: 0.5;
  }

  /* The name as wide as it is, so its first letters are what comes in at the edge. */
  .incoming {
    position: absolute;
    top: 0;
    bottom: 0;
    left: 0;
    max-width: 100%;
    box-sizing: border-box;
    display: flex;
    align-items: center;
    padding: 0 14px;
    overflow: hidden;
    color: var(--muted);
    font-size: calc(14 * var(--capped-rem) / 16);
    font-weight: 500;
    white-space: nowrap;
    text-overflow: ellipsis;
    pointer-events: none;
    transition: color 100ms;
  }

  .incoming.armed {
    color: var(--text);
  }

  .easing,
  .easing .moving,
  .easing .incoming,
  .easing .chip {
    transition: transform var(--motion) var(--ease), opacity var(--motion) var(--ease), color 100ms;
  }

  /* Pull to reload's chip, under the bar on top, out of the way of the page's touches. */
  .pull {
    position: absolute;
    top: 100%;
    left: 0;
    right: 0;
    height: 64px;
    overflow: hidden;
    pointer-events: none;
  }

  .chip {
    position: absolute;
    top: 0;
    left: 50%;
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--surface);
    box-shadow: var(--shadow-float);
    color: var(--accent);
    transition: background-color 100ms, color 100ms;
  }

  .chip > * {
    grid-area: 1 / 1;
  }

  .chip i {
    display: grid;
    color: var(--icon);
  }

  .chip.armed {
    background: var(--accent-fill);
  }

  .chip.armed i,
  .chip.spinning i {
    color: var(--on-accent);
  }

  .chip.spinning {
    background: var(--accent-fill);
  }

  .chip.spinning i {
    animation: spin calc(3 * var(--motion)) var(--ease);
  }

  .chip.gone {
    opacity: 0;
  }

  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
