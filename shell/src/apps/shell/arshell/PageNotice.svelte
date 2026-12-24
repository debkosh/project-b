<script>
  import { focusPage, question, shell } from '@/sdk/svelte.svelte.js';
  import { noticeAnswers, noticeAsks, noticeKey, runNotice, showOpened } from '@/sdk/notice.js';
  import CertificateCard from '@/ui/CertificateCard.svelte';
  import Icon from './Icon.svelte';

  // Over a pane's page that failed, crashed, was blocked, has a bad certificate or is a
  // dangerous site's, which otherwise shows blank: Go's notice (docs/daily-driver.md,
  // docs/blocking.md), its sentence, its second line and its actions as buttons, the primary
  // one first, on the card in the page's colour. The warning is in --danger for a bad
  // certificate or a dangerous site. A warning's Details, after its answers, opens in place what
  // is wrong, View certificate, which shows the certificate that failed over the notice, and
  // last Open anyway (docs/cert-error-page.md): its room is kept while it is closed, so nothing
  // moves, and what it opens takes no press in its first half second. The certificate closed,
  // the keyboard goes back to its link.
  let { tab } = $props();
  const notice = $derived(tab.notice);
  let showCert = $state(false);
  let link = $state();
  let open = $state(false);
  let more = $state();
  $effect(() => {
    if (open && more) showOpened(more);
  });
  const key = $derived(noticeKey(tab));
  $effect(() => {
    key;
    showCert = open = false;
  });
  function closeCert() {
    showCert = false;
    link?.focus();
  }
  const host = $derived((tab.url || '').replace(/^https?:\/\//, '').replace(/[/?#].*$/, ''));

  function run(id) {
    runNotice(tab, id);
    if (id !== 'back') focusPage();
  }
</script>

<div class="notice" use:shell role="alert" data-kind={notice.kind}>
  <div class="in" use:question={noticeAsks(tab)}>
    <span class="mark"><Icon name={notice.kind === 'crashed' ? 'reload' : 'warn'} size={32} /></span>
    <p class="said">{notice.title}</p>
    {#if notice.detail}<p class="detail">{notice.detail}</p>{/if}
    {#if notice.actions.length || notice.more}
      <div class="actions">
        {#each noticeAnswers(notice) as a (a.id)}
          <button type="button" class="text-button" class:primary={a.primary} class:quiet={!a.primary} onclick={() => run(a.id)}>{a.title}</button>
        {/each}
        {#if notice.more}
          <button type="button" class="text-button quiet details" aria-expanded={open} aria-controls="notice-more-{tab.id}" data-notice-details onclick={() => (open = !open)}>Details <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={open ? 'M3 7.5 6 4.5l3 3' : 'M3 4.5 6 7.5l3-3'} /></svg></button>
        {/if}
      </div>
    {/if}
    {#if notice.more}
      <div bind:this={more} id="notice-more-{tab.id}" class="more" class:shut={!open} use:question={{ key: open }}>
        <p class="detail">{notice.more.text}</p>
        <div class="ways">
          {#if notice.kind === 'certificate' && tab.certificate}
            <button type="button" class="link" data-notice-certificate bind:this={link} onclick={() => (showCert = true)}>View certificate</button>
          {/if}
          {#each notice.more.actions as a (a.id)}
            <button type="button" class="link past" onclick={() => run(a.id)}>{a.title}</button>
          {/each}
        </div>
      </div>
    {/if}
  </div>
  {#if showCert && tab.certificate}<CertificateCard cert={tab.certificate} {host} onback={closeCert} />{/if}
</div>

<style>
  /* View certificate: a way to look rather than to go on, in muted words, never a button's
     weight beside the answers. */
  .link {
    padding: 4px 8px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--g-ink-muted);
    font: inherit;
    font-size: calc(13 * var(--capped-rem) / 16);
    text-decoration: underline;
    text-underline-offset: 2px;
    cursor: pointer;
  }

  /* The way past, last: words with no line. */
  .past {
    text-decoration: none;
  }

  .link:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }

  .notice {
    position: absolute;
    inset: 0;
    z-index: 2;
    background: Canvas;
    color: var(--g-ink);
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

  /* Its words, answers and links all grow by the same amount with the person's text size. */
  .actions .text-button {
    font-size: calc(13 * var(--capped-rem) / 16);
  }

  .details {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }

  /* A warning's Details, under a line. Closed, it keeps its room. */
  .more {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
    width: 100%;
    max-width: 420px;
    margin-top: 8px;
    padding-top: 14px;
    border-top: 1px solid var(--line);
  }

  .shut {
    visibility: hidden;
  }

  .ways {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 4px 16px;
  }

  .mark {
    color: var(--g-ink-muted);
  }

  [data-kind='certificate'] .mark,
  [data-kind='unsafe'] .mark {
    color: var(--danger);
  }

  p {
    max-width: 420px;
    margin: 0;
    overflow-wrap: anywhere;
  }

  .said {
    font-size: calc(15 * var(--capped-rem) / 16);
    font-weight: 600;
  }

  .detail {
    color: var(--g-ink-muted);
    font-size: calc(13 * var(--capped-rem) / 16);
    line-height: 1.45;
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
    margin-top: 12px;
  }
</style>
