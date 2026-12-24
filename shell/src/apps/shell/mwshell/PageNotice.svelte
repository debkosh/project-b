<script>
  import { focusPage, question, shell } from '@/sdk/svelte.svelte.js';
  import { noticeAnswers, noticeAsks, noticeKey, runNotice, showOpened } from '@/sdk/notice.js';
  import Icon from './Icon.svelte';

  // Over a page that failed, crashed, was blocked or has a bad certificate, which otherwise
  // shows blank: Go's notice (docs/daily-driver.md), its sentence, its second line and its
  // actions as buttons, the primary one first. A failed or crashed page's Details is one of
  // Go's actions, which opens its report in a tab (docs/crash-and-error-reports.md).
  // A warning's answers, a certificate's, a clock's or any with a way past, stand one under
  // another: the safe one filled, the others in accent words, and last, in muted words,
  // Continue to site or Details (docs/ux-guide.md). Details opens in place what is wrong, View
  // certificate, which opens the certificate's sheet (oncertificate, docs/cert-error-page.md),
  // and last Open anyway: its room is kept while it is closed, so nothing moves, and what it
  // opens takes no press in its first half second. A wrong clock's has a clock for its mark.
  let { tab, oncertificate } = $props();
  const notice = $derived(tab.notice);
  const answers = $derived(noticeAnswers(notice).filter((a) => a.id !== 'proceed'));
  const past = $derived(notice.actions.find((a) => a.id === 'proceed'));
  const stack = $derived(notice.kind === 'certificate' || notice.kind === 'clock' || !!past || !!notice.more);
  const viewable = $derived(notice.kind === 'certificate' && !!tab.certificate && !!oncertificate);

  let open = $state(false);
  let more = $state();
  $effect(() => {
    if (open && more) showOpened(more);
  });
  const key = $derived(noticeKey(tab));
  $effect(() => {
    key;
    open = false;
  });

  function run(id) {
    runNotice(tab, id);
    if (id !== 'back') focusPage();
  }
</script>

<div class="notice" use:shell role="alert" data-kind={notice.kind}>
  <div class="in" use:question={noticeAsks(tab)}>
    <span class="mark"><Icon name={notice.kind === 'crashed' ? 'reload' : notice.kind === 'clock' ? 'clock' : 'warn'} size={32} /></span>
    <p class="said">{notice.title}</p>
    {#if notice.detail}<p class="code">{notice.detail}</p>{/if}
    {#if notice.actions.length || notice.more}
      <div class="actions" class:stack>
        {#each answers as a (a.id)}
          <button class="text-button" class:primary={a.primary} class:quiet={!a.primary} class:link={stack && !a.primary} onclick={() => run(a.id)}>{a.title}</button>
        {/each}
        {#if past}
          <button class="text-button quiet past" onclick={() => run(past.id)}>{past.title}</button>
        {/if}
        {#if notice.more}
          <button class="text-button quiet details" aria-expanded={open} aria-controls="notice-more-{tab.id}" data-notice-details onclick={() => (open = !open)}>Details <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={open ? 'M3 7.5 6 4.5l3 3' : 'M3 4.5 6 7.5l3-3'} /></svg></button>
        {/if}
      </div>
    {/if}
    {#if notice.more}
      <div bind:this={more} id="notice-more-{tab.id}" class="more stack" class:shut={!open} use:question={{ key: open }}>
        <p class="code">{notice.more.text}</p>
        {#if viewable}
          <button class="text-button link" data-notice-certificate onclick={oncertificate}>View certificate</button>
        {/if}
        {#each notice.more.actions as a (a.id)}
          <button class="text-button quiet past" onclick={() => run(a.id)}>{a.title}</button>
        {/each}
      </div>
    {/if}
  </div>
</div>

<style>
  .notice {
    position: absolute;
    inset: 0;
    z-index: 2;
    background: var(--bar);
    color: var(--text);
  }

  .in {
    display: flex;
    flex-direction: column;
    align-items: center;
    /* From the top once it is taller than its place, so its top can be reached. */
    justify-content: safe center;
    gap: 8px;
    height: 100%;
    padding: 24px;
    box-sizing: border-box;
    overflow-y: auto;
    text-align: center;
  }

  .in > * {
    flex: none;
  }

  .details {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
  }

  /* A warning's Details, under a line. Closed, it keeps its room. */
  .more {
    display: flex;
    align-items: center;
    width: 100%;
    max-width: 360px;
    margin-top: 4px;
    padding-top: 12px;
    border-top: 1px solid var(--line);
  }

  .more .code {
    margin-bottom: 4px;
    font-size: calc(13 * var(--capped-rem) / 16);
  }

  .shut {
    visibility: hidden;
  }

  .mark {
    color: var(--muted);
  }

  [data-kind='certificate'] .mark,
  [data-kind='unsafe'] .mark {
    color: var(--danger);
  }

  p {
    margin: 0;
    overflow-wrap: anywhere;
  }

  .said {
    font-size: calc(15 * var(--capped-rem) / 16);
    font-weight: 600;
  }

  .code {
    max-width: 320px;
    color: var(--muted);
    font-size: calc(12 * var(--capped-rem) / 16);
    line-height: 1.45;
  }

  /* The primary action has a line of its own, the width of a phone's; the quiet ones sit
     in a row under it, wrapping when they must. */
  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
    width: 100%;
    max-width: 360px;
    margin-top: 12px;
  }

  .primary {
    flex: 1 0 100%;
  }

  /* A warning's answers stand one under another, each the width of the first. */
  .stack {
    flex-direction: column;
    flex-wrap: nowrap;
    gap: 0;
  }

  /* flex: none, as the row's 100% basis would be a height in a column. */
  .stack button {
    flex: none;
    width: 100%;
  }

  .stack .primary {
    margin-bottom: 8px;
  }

  /* Its other answers and View certificate: accent words, no line or fill. */
  .link {
    border-color: transparent;
    background: none;
    color: var(--accent);
  }

  /* The way past a warning: muted words, last, the quietest answer. */
  .past {
    color: var(--muted);
  }

  /* The native Mobile shell's corner, 8: a text button's 6 at a phone's size. */
  button {
    min-height: 48px;
    padding: 0 12px;
    border-radius: 8px;
    /* As the words over it: all grow by the same amount with the person's text size. */
    font-size: calc(14 * var(--capped-rem) / 16);
  }
</style>
