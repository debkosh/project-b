<script>
  import { downloadAction } from '@/sdk/svelte.svelte.js';
  import { folder } from '@/ui/downloads.js';

  // A download's Details, opened out under its row in a Svelte shell's Downloads list
  // (docs/daily-driver.md, "Details"): From, its whole address with Copy link, or for a file
  // the app kept itself what it is; the name its server gave it, when it was named after its
  // page; and the folder it is saved in; and for a failed one, why in words with Report, which
  // opens the Report page with its report (docs/crash-and-error-reports.md); and for a
  // dangerous site's, stopped, what that site may do, and its address when it came by a redirect. Downloads.vue
  // draws the same for the Vue shells. id is the row's Details control's aria-controls; why
  // is the reason in words, "" for none.
  let { d, id, why = '' } = $props();

  let copied = $state(false);
  let timer = 0;
  function copyLink() {
    downloadAction(d.id, 'copyLink');
    copied = true;
    clearTimeout(timer);
    timer = setTimeout(() => (copied = false), 1500);
  }
</script>

<dl {id} class="details">
  {#if d.stopped}
    <dt>Stopped</dt>
    <dd><span class="value">{d.stopped}</span></dd>
  {:else if d.state === 'failed'}
    <dt>Failed</dt>
    <dd>
      {#if why}<span class="value">{why}</span>{/if}
      <button type="button" class="text-button quiet copy" onclick={() => downloadAction(d.id, 'report')}>Report</button>
    </dd>
  {/if}
  <dt>From</dt>
  {#if d.url}
    <dd>
      <span class="value">{d.url}</span>
      <button type="button" class="text-button quiet copy" onclick={copyLink}>{copied ? 'Copied' : 'Copy link'}</button>
    </dd>
  {:else}
    <dd><span class="value">{d.from || 'This app'}</span></dd>
  {/if}
  <!-- A stopped one that was redirected: the dangerous site's own address. -->
  {#if d.via}
    <dt>Through</dt>
    <dd><span class="value">{d.via}</span></dd>
  {/if}
  <!-- One named after its page keeps the name its server gave it. -->
  {#if d.original}
    <dt>Named</dt>
    <dd><span class="value">from {d.original}</span></dd>
  {/if}
  {#if d.path}
    <dt>{d.state === 'done' ? 'Saved in' : 'Saving to'}</dt>
    <dd><span class="value">{folder(d.path)}</span></dd>
  {/if}
</dl>

<style>
  /* Under the row: a label column and its values, each address or folder whole, broken
     wherever it must be. */
  .details {
    grid-column: 2 / span 2;
    display: grid;
    grid-template-columns: auto 1fr;
    align-items: baseline;
    gap: 4px 10px;
    margin: 6px 0 2px;
    font-size: calc(12rem / 16);
  }

  dt {
    color: var(--muted);
  }

  dd {
    margin: 0;
    min-width: 0;
  }

  .value {
    overflow-wrap: anywhere;
    user-select: text;
  }

  /* The design system's quiet text button at the list's size, as Downloads.vue draws it. */
  .copy {
    min-height: 26px;
    margin-left: 4px;
    padding: 0 6px;
    color: var(--accent);
  }
</style>
