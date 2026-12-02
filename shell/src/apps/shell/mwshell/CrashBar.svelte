<script>
  import { crashPaths, send, shell, state } from '@/sdk/svelte.svelte.js';

  // The last run's crash, in a line over the toolbar until it is dismissed: a sentence that
  // fits its line (docs/design-system.md), with Details, which opens the whole report in a
  // tab, to read before choosing to share or save it there
  // (docs/crash-and-error-reports.md).
</script>

{#if state.crashLog}
  <div class="crash" use:shell title={crashPaths(state)}>
    <span role="status">Project B crashed last time</span>
    <button class="text-button quiet" onclick={() => send({ t: 'crashDetails' })}>Details</button>
    <button class="text-button quiet" onclick={() => send({ t: 'dismissCrash' })}>Dismiss</button>
  </div>
{/if}

<style>
  .crash {
    flex: none;
    display: flex;
    align-items: center;
    gap: 4px;
    height: 49px;
    padding: 0 4px 0 16px;
    background: var(--bar);
    border-top: 1px solid var(--line);
    font-size: calc(12 * var(--capped-rem) / 16);
  }

  button {
    height: 48px;
  }

  span {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
</style>
