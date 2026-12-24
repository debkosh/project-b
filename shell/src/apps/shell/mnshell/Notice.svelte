<script>
  import { question, shell } from '@/sdk/svelte.svelte.js';
  import { noticeAnswers, noticeAsks, noticeKey, runNotice, showOpened } from '@/sdk/notice.js';
  import CertificateCard from '@/ui/CertificateCard.svelte';

  // Over a page with nothing to show: Go's sentence, its second line, and its actions as
  // buttons, the primary one first. An alert, flat on the bar's colour. A warning's Details,
  // after its answers, opens in place what is wrong, View certificate, which shows the
  // certificate that failed over the notice, and last Open anyway (docs/cert-error-page.md):
  // its room is kept while it is closed, so nothing moves, and what it opens takes no press in
  // its first half second. The certificate closed, the keyboard goes back to its link.
  let { tab } = $props();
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
</script>

<div class="notice" use:shell role="alert">
  <div class="in" use:question={noticeAsks(tab)}>
    <p class="title">{tab.notice.title}</p>
    {#if tab.notice.detail}<p class="detail">{tab.notice.detail}</p>{/if}
    {#if tab.notice.actions.length || tab.notice.more}
      <div class="actions">
        {#each noticeAnswers(tab.notice) as a (a.id)}
          <button class="words" class:primary={a.primary} class:past={a.id === 'proceed'} onclick={() => runNotice(tab, a.id)}>{a.title}</button>
        {/each}
        {#if tab.notice.more}
          <button class="words details" aria-expanded={open} aria-controls="notice-more-{tab.id}" data-notice-details onclick={() => (open = !open)}>Details <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={open ? 'M3 7.5 6 4.5l3 3' : 'M3 4.5 6 7.5l3-3'} /></svg></button>
        {/if}
      </div>
    {/if}
    {#if tab.notice.more}
      <div bind:this={more} id="notice-more-{tab.id}" class="more" class:shut={!open} use:question={{ key: open }}>
        <p class="detail">{tab.notice.more.text}</p>
        <div class="ways">
          {#if tab.notice.kind === 'certificate' && tab.certificate}
            <button type="button" class="link" data-notice-certificate bind:this={link} onclick={() => (showCert = true)}>View certificate</button>
          {/if}
          {#each tab.notice.more.actions as a (a.id)}
            <button type="button" class="link past" onclick={() => runNotice(tab, a.id)}>{a.title}</button>
          {/each}
        </div>
      </div>
    {/if}
  </div>
  {#if showCert && tab.certificate}<CertificateCard cert={tab.certificate} {host} onback={closeCert} />{/if}
</div>

<style>
  .notice {
    position: absolute;
    inset: 0;
    background: var(--bar);
  }

  .in {
    display: flex;
    flex-direction: column;
    align-items: center;
    /* From the top once it is taller than its place, so its top can be reached. */
    justify-content: safe center;
    gap: 10px;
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
  .actions .words {
    height: auto;
    min-height: 28px;
    font-size: calc(13 * var(--capped-rem) / 16);
  }

  .details {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    border-color: transparent;
    color: var(--muted);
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

  .details[aria-expanded='true'] {
    background: var(--accent-tint);
    color: var(--text);
  }

  p {
    margin: 0;
    line-height: 1.4;
  }

  .title {
    font-size: calc(15 * var(--capped-rem) / 16);
    font-weight: 600;
  }

  .detail {
    max-width: 420px;
    color: var(--muted);
    font: calc(12 * var(--capped-rem) / 16) / 1.5 var(--mono);
    overflow-wrap: anywhere;
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
    margin-top: 8px;
  }

  /* View certificate: a way to look rather than to go on, in muted words, never a button's
     weight beside the answers. */
  .link {
    padding: 4px 8px;
    border: 0;
    background: none;
    color: var(--muted);
    font: inherit;
    font-size: calc(12 * var(--capped-rem) / 16);
    text-decoration: underline;
    text-underline-offset: 2px;
    cursor: pointer;
  }

  /* The way past a warning, Open anyway or Continue to site: muted words with no line, last,
     the quietest answer (docs/ux-guide.md). */
  .past {
    border-color: transparent;
    color: var(--muted);
    text-decoration: none;
  }
</style>
