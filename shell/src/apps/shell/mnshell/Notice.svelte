<script>
  import { shell } from '@/sdk/svelte.svelte.js';
  import { noticeAnswers, runNotice } from '@/sdk/notice.js';
  import CertificateCard from '@/ui/CertificateCard.svelte';

  // Over a page with nothing to show: Go's sentence, its second line, and its actions as
  // buttons, the primary one first. An alert, flat on the bar's colour. A certificate's
  // notice has View certificate under its answers, a quiet link, which shows the certificate
  // that failed over the notice (docs/cert-error-page.md); closed, the keyboard goes back to
  // the link.
  let { tab } = $props();
  let showCert = $state(false);
  let link = $state();
  $effect(() => {
    tab.id;
    showCert = false;
  });
  function closeCert() {
    showCert = false;
    link?.focus();
  }
  const host = $derived((tab.url || '').replace(/^https?:\/\//, '').replace(/[/?#].*$/, ''));
</script>

<div class="notice" use:shell role="alert">
  <p class="title">{tab.notice.title}</p>
  {#if tab.notice.detail}<p class="detail">{tab.notice.detail}</p>{/if}
  {#if tab.notice.actions.length}
    <div class="actions">
      {#each noticeAnswers(tab.notice) as a (a.id)}
        <button class="words" class:primary={a.primary} class:past={a.id === 'proceed'} onclick={() => runNotice(tab, a.id)}>{a.title}</button>
      {/each}
    </div>
  {/if}
  {#if tab.notice.kind === 'certificate' && tab.certificate}
    <button class="link" data-notice-certificate bind:this={link} onclick={() => (showCert = true)}>View certificate</button>
    {#if showCert}<CertificateCard cert={tab.certificate} {host} onback={closeCert} />{/if}
  {/if}
</div>

<style>
  .notice {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 10px;
    padding: 24px;
    box-sizing: border-box;
    background: var(--bar);
    text-align: center;
  }

  p {
    margin: 0;
    line-height: 1.4;
  }

  .title {
    font-size: 15px;
    font-weight: 600;
  }

  .detail {
    max-width: 420px;
    color: var(--muted);
    font: 12px/1.5 var(--mono);
    overflow-wrap: anywhere;
  }

  .actions {
    display: flex;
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
    font-size: calc(12rem / 16);
    text-decoration: underline;
    text-underline-offset: 2px;
    cursor: pointer;
  }

  /* The way past a warning, Open anyway or Continue to site: muted words with no line, last,
     the quietest answer (docs/ux-guide.md). */
  .past {
    border-color: transparent;
    color: var(--muted);
  }
</style>
