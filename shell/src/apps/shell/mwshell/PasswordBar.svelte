<script>
import { hostName } from '@/names.js';
  import { send, shell, state as go } from '@/sdk/svelte.svelte.js';
  import { pushEscape } from '@/ui/escape.js';
  import { swipeAway } from '@/ui/swipeAway.js';
  import Icon from './Icon.svelte';

  // The saved logins Go offers at a field of the page the person pressed
  // (docs/password-autofill.md), as a phone has them: chips in a bar over the foot of the
  // page, which is just above the keyboard while it is up, as the bars under the page step
  // aside then. It is the shell's, outside the page. A tap on a chip fills that login;
  // nothing is filled before. Manage, at its end, opens Settings at Passwords. For a field
  // in a frame of another site, a line over the chips says whose logins they are.
  // At a field for a new password a Generate chip joins them (docs/password-autofill.md,
  // recommendation 7), and grows the bar into the generated passwords, above the keyboard:
  // a heading row with Shorter, the length, Longer and New passwords, then a row per kind,
  // 44px each. A tap on one fills it; the back key goes back to the chips.
  // It goes as Chrome's keyboard accessory does: it is there for the keyboard, so when the
  // keyboard goes down, by the back key or its own, the bar steps away, and comes back
  // with it at a press in the field. A touch on the bar takes the keyboard down too, to
  // pick a chip: that keeps it. With the keyboard down, the back key or a swipe down
  // closes it, until the next press in a field (docs/password-autofill.md, "On a phone").
  let { tab, hidden, keyboard, onlifted = () => {} } = $props();

  const offered = $derived(!hidden && go.passwordOffer && Number(go.passwordOffer.tab) === tab ? go.passwordOffer : null);
  let away = $state(false);
  let touched = 0;
  let was = null;
  $effect(() => {
    if (keyboard) away = false;
    else if (was && performance.now() - touched > 1000) away = true;
    was = keyboard;
  });
  let awayFor = 0;
  $effect(() => {
    if (offered && offered.id !== awayFor) {
      awayFor = offered.id;
      away = false;
    }
  });
  const offer = $derived(away ? null : offered);
  const dismiss = () => offer && send({ t: 'passwordDismiss', offer: offer.id });
  // Dragged, it rides over the toolbar from the press until it has gone or come back: the
  // slide off or back is the shell's motion, inside 400ms.
  let down = 0;
  function held(on, moved) {
    clearTimeout(down);
    if (on) onlifted(true);
    else if (!moved) onlifted(false);
    else down = setTimeout(() => onlifted(false), 450);
  }
  $effect(() => () => {
    clearTimeout(down);
    onlifted(false);
  });
  $effect(() => {
    if (offer && !offer.generating && !keyboard) return pushEscape(dismiss);
  });
  const pageHost = $derived.by(() => {
    try {
      return hostName(go.tabs.find((t) => t.id === tab).url);
    } catch {
      return '';
    }
  });
  // A long host keeps its two ends, where the site is.
  const short = (host) => (host.length > 24 ? `${host.slice(0, 9)}…${host.slice(-14)}` : host);

  // A tap in its first half second is no pick: a page can't bring the bar up under a tap
  // already on its way.
  let since = 0;
  let last = 0;
  $effect(() => {
    if (offer && offer.id !== last) {
      last = offer.id;
      since = performance.now();
    }
  });
  function pick(login) {
    if (performance.now() - since < 500) return;
    send({ t: 'passwordPick', offer: offer.id, login: login.id });
  }
  function manage() {
    send({ t: 'passwordDismiss', offer: offer.id });
    send({ t: 'passwordsManage' });
  }

  // What Go generated for this offer, while the bar shows it; each new set has its own half
  // second before a tap on it picks.
  const generated = $derived(offer?.generating && go.passwordGenerated?.offer === offer.id ? go.passwordGenerated : null);
  $effect(() => {
    if (generated) since = performance.now();
  });
  $effect(() => {
    if (offer?.generating) return pushEscape(() => send({ t: 'passwordGenerateBack', offer: offer.id }));
  });
  const generate = (length = 0) => send({ t: 'passwordGenerate', offer: offer.id, length });
  function pickKind(k) {
    if (performance.now() - since < 500) return;
    send({ t: 'passwordGeneratePick', offer: offer.id, kind: k.kind });
  }

  // A tap on the bar takes the keyboard down, as a touch on the shell does, and the bar
  // goes down with it while the finger is still on the glass: the click that follows is
  // aimed at where the chip was, and is lost. So a tap is the finger coming up where it
  // went down, told to the control it went down on, which keeps the finger wherever the
  // control goes. A finger that moved was scrolling the chips. The click that would follow
  // the finger is stopped, as it would land on whatever the bar left there; a click with
  // no finger before it still serves a screen reader.
  function tap(el, run) {
    let down = null;
    let tapped = 0;
    const start = (e) => (down = { id: e.pointerId, x: e.clientX, y: e.clientY });
    const cancel = () => (down = null);
    const end = (e) => {
      const d = down;
      down = null;
      if (!d || d.id !== e.pointerId || Math.hypot(e.clientX - d.x, e.clientY - d.y) > 10) return;
      tapped = performance.now();
      run();
    };
    // The finger's own end comes after its pointer's: stopping it stops its click.
    const lifted = (e) => {
      if (performance.now() - tapped < 100) e.preventDefault();
    };
    const click = () => {
      if (performance.now() - tapped > 700) run();
    };
    el.addEventListener('pointerdown', start);
    el.addEventListener('pointerup', end);
    el.addEventListener('pointercancel', cancel);
    el.addEventListener('touchend', lifted, { passive: false });
    el.addEventListener('click', click);
    return {
      update: (next) => (run = next),
      destroy() {
        el.removeEventListener('pointerdown', start);
        el.removeEventListener('pointerup', end);
        el.removeEventListener('pointercancel', cancel);
        el.removeEventListener('touchend', lifted);
        el.removeEventListener('click', click);
      },
    };
  }
</script>

{#if offer}
  <div class="slot" use:shell use:swipeAway={{ close: dismiss, ways: ['down'], held }} onpointerdowncapture={() => (touched = performance.now())} role="group" aria-label={`Saved passwords for ${offer.site}`}>
    {#if offer.framed}
      <div class="whose">This sign-in is from <b>{offer.site}</b>{#if pageHost}, shown inside {pageHost}{/if}.</div>
    {/if}
    {#if offer.insecure}
      <div class="whose">This page isn't secure: what you fill could be read on the way.</div>
    {/if}
    {#if generated}
      <div class="generated">
        <div class="head">
          <span class="title">Generate</span>
          <button class="step" aria-label="Shorter" disabled={generated.length <= generated.min} use:tap={() => generate(generated.length - 1)}>−</button>
          <span class="length" role="status" aria-label="Length, {generated.length} characters">{generated.length}</span>
          <button class="step" aria-label="Longer" disabled={generated.length >= generated.max} use:tap={() => generate(generated.length + 1)}>+</button>
          <button class="step" aria-label="New passwords" use:tap={() => generate(generated.length)}><Icon name="retry" /></button>
        </div>
        {#each generated.kinds as k, i (k.kind)}
          <button class="made" class:at={offer.at === i} aria-current={offer.at === i || undefined} use:tap={() => pickKind(k)}>
            <span class="password">{k.password}</span>
            <span class="kind-tag">{k.tag}</span>
          </button>
        {/each}
      </div>
    {:else}
      <div class="bar">
        <div class="chips">
          {#each offer.logins as l, i (l.id)}
            <button class="chip" class:at={offer.at === i} aria-current={offer.at === i || undefined} use:tap={() => pick(l)}>
              <svg class="key" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <circle cx="5.25" cy="10.75" r="3.25" />
                <path d="M7.6 8.4 13.75 2.25M11 5l1.75 1.75M13 3l1.5 1.5" />
              </svg>
              <span class="name" class:none={!l.username}>{l.username || 'No username'}</span>
              {#if l.savedFor}<span class="for" title={l.savedFor}>saved for {short(l.savedFor)}</span>{/if}
            </button>
          {/each}
          {#if offer.generate}
            <button class="chip" class:at={offer.at === offer.logins.length} aria-current={offer.at === offer.logins.length || undefined} aria-label="Generate password" use:tap={() => generate()}>
              <svg class="key" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <circle cx="5.25" cy="10.75" r="3.25" />
                <path d="M7.6 8.4 11 5M9.25 6.75l1.25 1.25M12.75 1.25v4M10.75 3.25h4" />
              </svg>
              <span class="name">Generate</span>
            </button>
          {/if}
        </div>
        <button class="text-button quiet manage" aria-label="Manage passwords" use:tap={manage}>Manage</button>
      </div>
    {/if}
  </div>
{/if}

<style>
  /* Over the foot of the page, above the bars while they lie over it (--covered,
     App.svelte), and over a download's bar. */
  /* Armed, once letting go of a swipe would close it, its contents fade and its surface
     stays whole, so over the toolbar the two layers' words never mix (ux, 2026-12-14). */
  .slot > :global(*) {
    transition: opacity var(--motion) var(--ease);
  }

  .slot:global(.armed) > :global(*) {
    opacity: 0.5;
  }

  /* Up and down is the swipe that closes it; sideways scrolls the chips. */
  .slot {
    touch-action: pan-x;
    position: absolute;
    left: 0;
    right: 0;
    bottom: var(--covered, 0px);
    z-index: 4;
    background: var(--bar);
    border-top: 1px solid var(--line);
  }

  .whose {
    padding: 8px 16px 0;
    color: var(--muted);
    font-size: calc(12 * var(--capped-rem) / 16);
    line-height: calc(16 * var(--capped-rem) / 16);
  }

  .whose b {
    color: var(--text);
    font-weight: 600;
  }

  .bar {
    display: flex;
    align-items: center;
    height: 56px;
  }

  /* The chips run off the row's end and scroll sideways under a finger: the row fades into
     the bar there, so a chip that runs off reads as more to come, not as one cut. */
  .chips {
    flex: 1;
    min-width: 0;
    display: flex;
    gap: 8px;
    padding: 0 28px 0 12px;
    overflow-x: auto;
    scrollbar-width: none;
    mask-image: linear-gradient(to right, #000 calc(100% - 28px), transparent);
  }

  /* A chip: 40px drawn, in the bar's 56. */
  .chip {
    flex: none;
    display: flex;
    align-items: center;
    gap: 8px;
    max-width: 280px;
    height: 40px;
    padding: 0 14px 0 12px;
    border: 1px solid var(--line);
    border-radius: 20px;
    background: var(--surface);
    color: var(--text);
    font: inherit;
  }

  .chip.at {
    background: var(--accent-tint);
  }

  .key {
    flex: none;
    color: var(--icon);
  }

  .name,
  .for {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .for {
    flex: none;
    color: var(--muted);
    font-size: calc(12 * var(--capped-rem) / 16);
  }

  .none {
    color: var(--muted);
  }

  /* The generated passwords, in the bar's place: 44px rows, the password in monospace so
     l, 1, I, 0 and O differ, its tag muted at the end; the heading's buttons 44px targets. */
  .head {
    display: flex;
    align-items: center;
    height: 44px;
    padding: 0 4px 0 16px;
    color: var(--muted);
    font-size: calc(13 * var(--capped-rem) / 16);
  }

  .title {
    flex: 1;
  }

  .step {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    font-size: calc(18 * var(--capped-rem) / 16);
  }

  .step:disabled {
    opacity: 0.4;
  }

  .length {
    min-width: 2ch;
    color: var(--text);
    text-align: center;
  }

  .made {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 44px;
    padding: 4px 16px;
    border: 0;
    border-top: 1px solid var(--line);
    background: var(--surface);
    color: var(--text);
    font: inherit;
    text-align: left;
  }

  .made.at {
    background: var(--accent-tint);
  }

  .password {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: calc(15 * var(--capped-rem) / 16);
  }

  /* The kind's tag: muted words, as the desktop's, not the design system's boxed .tag. */
  .kind-tag {
    flex: none;
    color: var(--muted);
    font-size: calc(12 * var(--capped-rem) / 16);
  }

  /* Apart from the logins, after a hairline: words, so it never reads as one more login. */
  .manage {
    flex: none;
    height: 48px;
    margin: 0 4px 0 0;
    padding: 0 12px;
    border-left: 1px solid var(--line);
    border-radius: 0;
    color: var(--muted);
  }
</style>
