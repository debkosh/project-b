<script>
  import { question, shell } from '@/sdk/svelte.svelte.js';
  import { pushEscape } from '@/ui/escape.js';
  import { swipeAway } from '@/ui/swipeAway.js';
  import { motionMs } from '@/ui/motion.js';
  import { over } from './over.js';

  // A bottom sheet over the window: the backdrop, a tap on which closes it, and the panel,
  // which a swipe down on its handle closes too. label names it for a screen reader. With a
  // mouse, as in a narrow window on a tablet, Esc closes it too, and its rows light under the
  // pointer (docs/large-screens.md). Escape is a layer of escape.js's while it is open, so the
  // back key closes it the same way, and a layer opened inside it goes first. A foot, as Copy
  // all, stays in view under the body, which alone scrolls, however long or short the body is.
  // beside false leaves a tap beside the panel to do nothing. As it opens it has the keyboard,
  // and TalkBack reads its label (over.js). asks is given by a sheet that asks the person
  // something, which question it is: its first half second, once it has slid up, takes no press,
  // on it or beside it (sdk/question.js).
  let { label, onclose, children, foot, beside = true, asks = undefined } = $props();
  const guard = (el, key) => (key === undefined ? undefined : asked(el, key));
  const asked = (el, key) => {
    const q = question(el, { key, also: el.previousElementSibling });
    return { update: (next) => q.update({ key: next }), destroy: q.destroy };
  };
  $effect(() => pushEscape(() => onclose()));

  // A swipe down on the handle shows how far it has gone (docs/ux-guide.md, "Swipes and
  // drags"): the panel follows the finger down, and upward it resists, a fifth as fast. Past a
  // third of its height it is armed, the dim behind it at half; let go then, or flung, it
  // slides down from where it is and closes; short, it eases back up.
  let panel;
  let drop = $state(0);
  let lit = $state(false);
  let easing = $state(false);
  let leaving = $state(false);
  // Gone, as when a timer outlives the sheet: no wait.
  const ms = () => (panel ? motionMs(panel) : 0);

  function progress(way, d) {
    const y = way === 'up' ? -d : d;
    drop = y > 0 ? y : y / 5;
  }

  function back() {
    lit = false;
    easing = true;
    drop = 0;
    setTimeout(() => (easing = false), ms());
  }

  function close(way) {
    if (way === 'up') return back();
    if (!ms()) return onclose();
    easing = true;
    leaving = true;
    drop = panel.offsetHeight;
    setTimeout(onclose, ms());
  }
</script>

<div class="backdrop" class:easing class:lit class:leaving data-backdrop use:shell onclick={() => beside && onclose()} role="presentation"></div>
<div class="sheet" class:easing bind:this={panel} use:shell use:over use:guard={asks} role="dialog" aria-modal="true" aria-label={label} style:transform={drop ? `translateY(${drop}px)` : undefined}>
  <div class="handle" use:swipeAway={{ ways: ['down', 'up'], follow: false, reach: (way) => (way === 'down' ? panel.offsetHeight / 3 : Infinity), progress, armed: (way, on) => (lit = on), back, close }} role="presentation"><i></i></div>
  <div class="body">{@render children()}</div>
  {#if foot}<div class="foot">{@render foot()}</div>{/if}
</div>

<style>
  .backdrop {
    position: absolute;
    inset: 0;
    z-index: 10;
    background: color-mix(in srgb, var(--bar) 70%, transparent);
    transition: opacity 100ms;
  }

  .backdrop.lit {
    opacity: 0.5;
  }

  .backdrop.leaving {
    opacity: 0;
  }

  .backdrop.easing {
    transition: opacity var(--motion) var(--ease);
  }

  .sheet.easing {
    transition: transform var(--motion) var(--ease);
  }

  .sheet {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 11;
    display: flex;
    flex-direction: column;
    max-height: 85%;
    padding-bottom: 8px;
    background: var(--surface);
    border-radius: 16px 16px 0 0;
    box-shadow: var(--shadow-float);
    animation: rise var(--motion) var(--ease);
    /* It has the keyboard as it opens, and is no control: no ring. */
    outline: none;
  }

  .body {
    flex: 0 1 auto;
    min-height: 0;
    overflow-y: auto;
    overscroll-behavior: contain;
  }

  .foot {
    flex: none;
  }

  .handle {
    flex: none;
    display: grid;
    place-items: center;
    height: 20px;
    touch-action: none;
  }

  .handle i {
    width: 32px;
    height: 4px;
    border-radius: 2px;
    background: var(--line);
  }

  /* Any pointer that hovers, not only the first: a phone or a folded foldable with a mouse
     still names its finger first. */
  @media (any-hover: hover) {
    .sheet :global([role='menuitem']:hover:not(:disabled)) {
      background: var(--accent-tint);
    }
  }

  @keyframes rise {
    from { transform: translateY(100%); }
  }
</style>
