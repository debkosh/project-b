<script>
  import { untrack } from 'svelte';
  import { shell } from '@/sdk/svelte.svelte.js';
  import { pushEscape } from '@/ui/escape.js';
  import {
    alwaysTranslateLanguage,
    cancelTranslate,
    downloadWords,
    failedWords,
    languageName,
    neverTranslateLanguage,
    neverTranslateSite,
    showOriginal,
    translateNotNow,
    translatePage,
  } from '@/sdk/translate.js';
  import Icon from './Icon.svelte';

  // Translating the page, on a phone (docs/translate.md, ux's mock): the nudge card above the
  // address bar, from the active tab's translate. Offered: "Page in Japanese", Translate in
  // the accent, ⋯ with Never translate Japanese, Always translate Japanese and Never
  // translate this site, and ×, which is Not now; once a page, it goes when the page scrolls
  // and doesn't come back there. Downloading: two lines, a thin bar and Cancel. Failed:
  // "Failed: couldn't download Spanish" whole, on up to two lines, why under it when it is
  // known, Try again and ×. Translated: once, "Translated from
  // Japanese · Show original", with no ×; it goes on scroll or after 8 seconds. After that,
  // Show original is in the page menu. hidden, while a sheet is open or a page fills the
  // screen, it draws nothing. The window calls scrolled when the page scrolls.
  let { tab, hidden } = $props();

  const tr = $derived(tab?.translate || null);
  const id = $derived(tab?.id || 0);
  // Each page by its tab and address: the offer put away there, and its translated card
  // shown ('showing', then 'over').
  const page = $derived(`${tab?.id} ${tab?.url}`);
  let gone = $state({});
  let told = $state({});

  // The translated card shows once, as the page is first translated, for 8 seconds.
  $effect(() => {
    if (tr?.state !== 'translated') return;
    const at = page;
    untrack(() => {
      if (told[at]) return;
      told[at] = 'showing';
      setTimeout(() => told[at] === 'showing' && (told[at] = 'over'), 8000);
    });
  });

  const mode = $derived.by(() => {
    if (hidden || !tr) return '';
    const s = tr.state;
    if (s === 'offered' && !gone[page]) return 'offered';
    if (s === 'downloading' || s === 'failed') return s;
    if (s === 'translated' && told[page] === 'showing') return 'translated';
    return '';
  });

  const fromName = $derived(languageName(tr?.from));
  // What a download fetches: the languages other than English, which every translation goes
  // through.
  const fetching = $derived([tr?.from, tr?.into].filter((l) => l && l !== 'en').map(languageName).join(' and '));
  const progress = $derived(tr?.total ? Math.min(100, Math.round((100 * (tr.done || 0)) / tr.total)) : 0);

  // The page scrolling puts the offer and the translated card away for good on this page.
  export function scrolled() {
    if (mode === 'offered') gone[page] = true;
    if (mode === 'translated') told[page] = 'over';
    more = false;
  }

  function translate() {
    gone[page] = true;
    translatePage(id);
  }
  function answer(f) {
    more = false;
    gone[page] = true;
    f(id);
  }
  function original() {
    told[page] = 'over';
    gone[page] = true;
    showOriginal(id);
  }

  // The ⋯ menu, over the card's end.
  let more = $state(false);
  let menu = $state();
  let card = $state();
  $effect(() => {
    if (!more) return;
    return pushEscape(() => (more = false));
  });
  $effect(() => {
    if (mode !== 'offered') more = false;
  });
</script>

<svelte:window onpointerdowncapture={(e) => more && !menu?.contains(e.target) && !card?.contains(e.target) && (more = false)} />

<div class="slot" aria-live="polite">
  {#if mode}
    {#if more}
      <div class="menu" bind:this={menu} use:shell role="menu" aria-label="More translate choices">
        <button role="menuitem" onclick={() => answer(neverTranslateLanguage)}>Never translate {fromName}</button>
        <button role="menuitem" onclick={() => answer(alwaysTranslateLanguage)}>Always translate {fromName}</button>
        <button role="menuitem" onclick={() => answer(neverTranslateSite)}>Never translate this site</button>
      </div>
    {/if}
    <div class="card" class:column={mode === 'downloading'} bind:this={card} use:shell role="group" aria-label="Translate" data-state={mode}>
      <div class="line">
        <span class="mark"><Icon name="translate" /></span>
        {#if mode === 'offered'}
          <span class="words">Page in {fromName}</span>
          <button class="act" onclick={translate}>Translate</button>
          <button class="icon" aria-label="More translate choices" aria-haspopup="menu" aria-expanded={more} onclick={() => (more = !more)}><Icon name="dots" /></button>
          <button class="icon" aria-label="Not now" onclick={() => answer(translateNotNow)}><Icon name="close" /></button>
        {:else if mode === 'downloading'}
          <span class="words two">
            <span>Downloading {fetching}</span>
            <small>{downloadWords(tr)}</small>
          </span>
          <button class="act" onclick={() => cancelTranslate(id)}>Cancel</button>
        {:else if mode === 'failed'}
          <span class="words two">
            <span class="wrap">{failedWords(tr)}</span>
            {#if tr.error}<small>{tr.error}</small>{/if}
          </span>
          <button class="act" onclick={() => translatePage(id)}>Try again</button>
          <button class="icon" aria-label="Not now" onclick={() => answer(translateNotNow)}><Icon name="close" /></button>
        {:else}
          <span class="words">Translated from {fromName}</span>
          <button class="act" onclick={original}>Show original</button>
        {/if}
      </div>
      {#if mode === 'downloading'}
        <div class="bar" role="progressbar" aria-label="Downloading {fetching}" aria-valuemin="0" aria-valuemax="100" aria-valuenow={progress}><i style:width="{progress}%"></i></div>
      {/if}
    </div>
  {/if}
</div>

<style>
  /* Above the bars while they lie over the page (--covered, App.svelte), as the download
     bar is. */
  .slot {
    position: absolute;
    left: 8px;
    right: 8px;
    bottom: calc(8px + var(--covered, 0px));
    z-index: 3;
  }

  /* The nudge card: the surface, radius 16 and the floating shadow, as ux's mock has it. */
  .card {
    display: flex;
    flex-direction: column;
    justify-content: center;
    min-height: 52px;
    padding: 2px 4px 2px 14px;
    box-sizing: border-box;
    border: 1px solid var(--line);
    border-radius: 16px;
    background: var(--surface);
    box-shadow: var(--shadow-float);
    color: var(--text);
    animation: rise var(--motion) var(--ease);
  }

  .card.column {
    padding-bottom: 10px;
  }

  .line {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 48px;
  }

  .mark {
    flex: none;
    display: grid;
    color: var(--accent);
  }

  .words {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    font-size: calc(14 * var(--capped-rem) / 16);
    line-height: calc(18 * var(--capped-rem) / 16);
  }

  .words.two {
    display: flex;
    flex-direction: column;
  }

  /* A failure's heading is said whole, on up to two lines, as a long language name would
     otherwise be cut; Try again and × stay beside it, centred. */
  .words .wrap {
    display: -webkit-box;
    overflow: hidden;
    white-space: normal;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
  }

  .words small {
    color: var(--muted);
    font-size: calc(12 * var(--capped-rem) / 16);
    line-height: calc(15 * var(--capped-rem) / 16);
  }

  button {
    flex: none;
    height: 48px;
    border: 0;
    border-radius: 8px;
    background: none;
    font: inherit;
  }

  /* The one action, in the accent's words. */
  .act {
    padding: 0 10px;
    color: var(--accent);
    font-weight: 600;
    white-space: nowrap;
  }

  .icon {
    display: grid;
    place-items: center;
    width: 40px;
    padding: 0;
    color: var(--muted);
  }

  button:active {
    background: var(--accent-tint);
  }

  button:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring-inset);
  }

  .bar {
    height: 4px;
    margin: 0 10px 0 28px;
    overflow: hidden;
    border-radius: 2px;
    background: var(--line);
  }

  .bar i {
    display: block;
    height: 100%;
    background: var(--accent);
    transition: width 0.2s;
  }

  /* ⋯'s choices, over the card's end. */
  .menu {
    position: absolute;
    right: 4px;
    bottom: calc(100% + 6px);
    display: flex;
    flex-direction: column;
    min-width: 240px;
    padding: 6px 0;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface);
    box-shadow: var(--shadow-float);
  }

  .menu button {
    height: 44px;
    padding: 0 16px;
    border-radius: 0;
    color: var(--text);
    font-size: calc(14 * var(--capped-rem) / 16);
    text-align: left;
  }

  @keyframes rise {
    from { transform: translateY(16px); opacity: 0; }
  }
</style>
