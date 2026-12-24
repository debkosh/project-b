<script>
  import { untrack } from 'svelte';
  import { downloadAction, question, send, shell } from '@/sdk/svelte.svelte.js';
  import { HOLD, holdName } from '@/ui/holdName.js';
  import { swipeAway } from '@/ui/swipeAway.js';
  import Icon from './Icon.svelte';

  // A download seen as it happens (docs/shells.md, "A download you can see"): a small bar
  // over the foot of the page, above the toolbar. What it says is Go's download news
  // (core/app/downloads.go), the same for every phone shell; this only draws it, and keeps
  // a phone's rules for when: a start only while the app is showing, an end while the app
  // or the bar is, and nothing while hidden, while a sheet is open, which it must not
  // cover, or the Downloads page shows, which says it all already. Hidden, it goes, and
  // says nothing until that ends, so it never comes back over what the person went on to.
  // Away, while the soft keyboard is up, it keeps out of sight but keeps its news, and shows
  // it once the keyboard goes: a download started from the address or a form says so then,
  // its time, and the offer's one showing, starting only as it shows.
  // The first start may offer to show downloads in the system's notifications, with Allow
  // only; shown once, it never comes again. News goes after Go's time for it, 2 seconds, a
  // question 8; a press keeps it while held. A tap anywhere else puts it away, and a swipe
  // sideways or down on it slides it off (ui/swipeAway.js). A tap on its name opens
  // Downloads, or once the file is done, the file. The find bar is in the toolbar's place,
  // under it.
  // A running one's Pause (Resume) and Cancel, and a failed one's Retry, are 44px round icon
  // buttons in 48px targets, named by Go's word for TalkBack and when held (ui/holdName.js), so the name has
  // the room; Open and Allow stay words. It takes no press in its first half second, nor in the
  // first as its file is done, when Open comes (sdk/question.js).
  let { hidden, away, onlifted = () => {} } = $props();
  const icons = { pause: 'pause', resume: 'play', start: 'play', cancel: 'square', retry: 'retry' };

  // The news shown: Go's message, or null.
  let said = $state(null);
  let bar = $state();
  let timer = 0;
  let start = null;

  function wait() {
    clearTimeout(timer);
    timer = setTimeout(() => (said = null), said.lasts);
  }

  export function news(m) {
    const shown = said?.id === m.id;
    if (hidden) return;
    // Quiet news, its network going or back, only changes what a bar showing it says.
    if (m.quiet) {
      if (shown) said = { ...m, lasts: said.lasts };
      return;
    }
    const showing = document.visibilityState === 'visible';
    if (m.state === 'gone' || (m.state !== 'progress' && !shown && !showing) || (m.state === 'progress' && !showing)) {
      if (shown) dismiss();
      return;
    }
    said = m;
    if (away) return;
    // Held, it waits for the finger to lift.
    if (start === null) wait();
    else clearTimeout(timer);
    if (m.offer) send({ t: 'notificationsOffered' });
  }

  function dismiss() {
    clearTimeout(timer);
    clearTimeout(lowering);
    said = null;
    onlifted(false);
  }

  $effect(() => {
    if (hidden) dismiss();
  });

  // The keyboard coming stops the news' time; going, it shows the news and starts it.
  $effect(() => {
    const out = away;
    untrack(() => {
      if (!said) return;
      if (out) clearTimeout(timer);
      else {
        wait();
        if (said.offer) send({ t: 'notificationsOffered' });
      }
    });
  });

  function act(action) {
    if (action === 'allowNotifications') send({ t: 'allowNotifications' });
    else downloadAction(said.id, action);
    dismiss();
  }

  // The name: the file once it's done, else Downloads, where it can be seen and acted on.
  // A press held to keep the bar is not a tap.
  let long = false;
  function opened() {
    if (long) return;
    if (said.state === 'done') act('open');
    else {
      send({ t: 'run', text: 'downloads.show' });
      dismiss();
    }
  }

  // A press keeps the bar while held; a drag's lift is no tap.
  // From the press until it has gone or come back, the bar rides over the toolbar (App.svelte's
  // lifted), so a drag down and its fade stay in sight. Coming back takes the motion's time, and
  // going ends in dismiss; 400ms covers either.
  let lowering = 0;
  function held(on, moved) {
    clearTimeout(lowering);
    if (on) {
      start = Date.now();
      clearTimeout(timer);
      onlifted(true);
      return;
    }
    long = moved || Date.now() - start > HOLD;
    start = null;
    if (moved) lowering = setTimeout(() => onlifted(false), 400);
    else onlifted(false);
    if (said) wait();
  }
</script>

<svelte:window onpointerdowncapture={(e) => said && !bar?.contains(e.target) && dismiss()} />

<div class="slot" class:away aria-live="polite">
  {#if said}
    <div class="bar" bind:this={bar} use:shell use:question={{ key: `${said.id} ${said.state}` }} role="group" aria-label="Download" use:swipeAway={{ close: dismiss, ways: ['down', 'sideways'], held }}>
      {#if said.ask}
        <span class="mark" class:failed={said.mark === 'warn'}><Icon name={said.mark} /></span>
        <span class="text">
          <span class="words asking">{said.words}</span>
          <span class="ask">{said.ask}</span>
        </span>
      {:else}
        <button class="name" onclick={opened}>
          <span class="mark" class:failed={said.mark === 'warn'}><Icon name={said.mark} /></span>
          <span class="text"><span class="words">{said.words}</span></span>
        </button>
      {/if}
      <span class="acts">
        {#each said.actions as a (a.action)}
          {#if icons[a.action]}
            <button class="round" data-action={a.action} aria-label={a.label} use:holdName={a.label} onclick={() => act(a.action)}><Icon name={icons[a.action]} /></button>
          {:else}
            <button onclick={() => act(a.action)}>{a.label}</button>
          {/if}
        {/each}
      </span>
    </div>
  {/if}
</div>

<style>
  /* Above the bars while they lie over the page (--covered, App.svelte). */
  .slot {
    position: absolute;
    left: 8px;
    right: 8px;
    bottom: calc(8px + var(--covered, 0px));
    z-index: 3;
  }

  .slot.away {
    display: none;
  }

  /* Floating: the surface, a hairline, radius 8 and the floating shadow. */
  .bar {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 48px;
    padding: 0 4px 0 16px;
    box-sizing: border-box;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--surface);
    box-shadow: var(--shadow-float);
    color: var(--text);
    touch-action: none;
    animation: rise var(--motion) var(--ease);
  }

  /* Armed (ui/swipeAway.js), its contents at half and its surface solid, so they never mix
     with what is under it. */
  .bar > * {
    transition: opacity var(--motion) var(--ease);
  }

  .bar:global(.armed) > * {
    opacity: 0.5;
  }



  /* The mark and the name, one button the rest of the bar's width. */
  .name {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: inherit;
    height: auto;
    min-height: 48px;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-weight: inherit;
    text-align: left;
  }

  .mark {
    flex: none;
    display: grid;
    color: var(--icon);
  }

  .mark.failed {
    color: var(--danger);
  }

  .text {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    padding: 6px 0;
    font-size: calc(14 * var(--capped-rem) / 16);
    line-height: calc(18 * var(--capped-rem) / 16);
  }

  /* Two lines at most, so a failure's reason isn't cut off; a long name still ends in an
     ellipsis. Over a question, one line, so the question below is always whole. */
  .words {
    display: -webkit-box;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
  }

  .words.asking {
    -webkit-line-clamp: 1;
    word-break: break-all;
  }

  .ask {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .acts {
    flex: none;
    display: flex;
    align-items: center;
  }

  button {
    flex: none;
    height: 48px;
    padding: 0 16px;
    border: 0;
    border-radius: 8px;
    background: none;
    color: var(--icon);
    font: inherit;
    font-weight: 600;
  }

  /* An icon button: a 44px round button in the shell's 48px target, its press circle inside
     a clear 2px edge. */
  .round {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    padding: 0;
    border: 2px solid transparent;
    border-radius: 50%;
    background-clip: padding-box;
  }

  button:active {
    background: var(--accent-tint);
  }

  /* The tint's shorthand resets the clip: kept, the circle stays 44px. */
  .round:active {
    background-clip: padding-box;
  }

  button:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring-inset);
  }

  @keyframes rise {
    from { transform: translateY(16px); opacity: 0; }
  }
</style>
