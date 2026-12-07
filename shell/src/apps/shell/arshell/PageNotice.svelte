<script>
  import { focusPage, shell } from '@/sdk/svelte.svelte.js';
  import { noticeAnswers, runNotice } from '@/sdk/notice.js';
  import Icon from './Icon.svelte';

  // Over a pane's page that failed, crashed, was blocked, has a bad certificate or is a
  // dangerous site's, which otherwise shows blank: Go's notice (docs/daily-driver.md,
  // docs/blocking.md), its sentence, its second line and its actions as buttons, the primary
  // one first, on the card in the page's colour. The warning is in --danger for a bad
  // certificate or a dangerous site.
  let { tab } = $props();
  const notice = $derived(tab.notice);

  function run(id) {
    runNotice(tab, id);
    if (id !== 'back') focusPage();
  }
</script>

<div class="notice" use:shell role="alert" data-kind={notice.kind}>
  <span class="mark"><Icon name={notice.kind === 'crashed' ? 'reload' : 'warn'} size={32} /></span>
  <p class="said">{notice.title}</p>
  {#if notice.detail}<p class="detail">{notice.detail}</p>{/if}
  {#if notice.actions.length}
    <div class="actions">
      {#each noticeAnswers(notice) as a (a.id)}
        <button type="button" class="text-button" class:primary={a.primary} class:quiet={!a.primary} onclick={() => run(a.id)}>{a.title}</button>
      {/each}
    </div>
  {/if}
</div>

<style>
  .notice {
    position: absolute;
    inset: 0;
    z-index: 2;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 8px;
    padding: 24px;
    background: Canvas;
    color: var(--g-ink);
    text-align: center;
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
    font-size: calc(15rem / 16);
    font-weight: 600;
  }

  .detail {
    color: var(--g-ink-muted);
    font-size: calc(13rem / 16);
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
