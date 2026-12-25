<script>
  import LeavingLists from '@/ui/LeavingLists.svelte';
  import { leavingAnswer } from '@/ui/leaving.js';
  import { send, shell, state as go } from '@/sdk/svelte.svelte.js';
  import { pushEscape } from '@/ui/escape.js';
  import { OVER_ALL } from '@/ui/top.js';
  import { over } from './over.js';

  // Go's one question before pages close together (docs/leave-site.md), as closing a group:
  // in the middle of the screen, over any sheet, as a phone's dialogs are. The back key,
  // Escape and a press outside change nothing: it is a layer of escape.js's, over the sheet's.
  const question = $derived(go.leaving);
  const id = $derived(question?.id);
  $effect(() => {
    if (id) return pushEscape(() => answer(false), OVER_ALL);
  });

  function answer(leave) {
    if (question) send(leavingAnswer(question, leave));
  }

  // The two buttons on lines of their own, as at a large text size: then each fills its line.
  let stacked = $state(false);
  function lines(row) {
    const watch = new ResizeObserver(() => (stacked = row.firstElementChild.offsetTop !== row.lastElementChild.offsetTop));
    watch.observe(row);
    return { destroy: () => watch.disconnect() };
  }
</script>

{#if question}
  {#key question.id}
    <dialog use:over={OVER_ALL} role="alertdialog" aria-label={question.title} aria-describedby="m-leaving" oncancel={(e) => { e.preventDefault(); answer(false); }}>
      <div class="outside" use:shell role="presentation" onclick={() => answer(false)}></div>
      <div class="card">
        <h2>{question.title}</h2>
        <div id="m-leaving" class="lists"><LeavingLists lists={question.lists} /></div>
        <div class="buttons" class:stacked use:lines>
          <button type="button" class="text-button" onclick={() => answer(false)}>{question.stay}</button>
          <button type="button" class="text-button primary" onclick={() => answer(true)}>{question.leave}</button>
        </div>
      </div>
    </dialog>
  {/key}
{/if}

<style>
  /* The measures of a page's dialog (PageDialog.svelte). */
  dialog {
    outline: none;
    width: calc(100% - 48px);
    max-width: 400px;
    max-height: calc(100% - 48px);
    padding: 0;
    box-sizing: border-box;
    border: 0;
    border-radius: 16px;
    background: var(--surface);
    color: var(--text);
    box-shadow: var(--shadow-float);
  }

  dialog::backdrop {
    background: color-mix(in srgb, var(--bar) 70%, transparent);
  }

  /* All the screen, so a press beside the card is the shell's and not the page's under it. */
  .outside {
    position: fixed;
    inset: 0;
    z-index: -1;
  }

  .card {
    display: flex;
    flex-direction: column;
    max-height: calc(100vh - 48px);
    padding: 24px 24px 12px;
    box-sizing: border-box;
  }

  h2 {
    flex: none;
    margin: 0 0 12px;
    font-size: calc(17rem / 16);
    font-weight: 600;
  }

  .lists {
    --leaving-row: 36px;
    container: leaving / inline-size;
    min-height: 0;
    overflow-y: auto;
    font-size: calc(15rem / 16);
  }

  /* At a large text size the two don't fit side by side, and the one that acts goes on top. */
  .buttons {
    flex: none;
    flex-wrap: wrap-reverse;
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
  }

  .stacked button {
    flex-grow: 1;
  }

  .buttons button {
    min-width: 64px;
    min-height: 48px;
    padding: 0 16px;
    font-size: calc(15rem / 16);
  }
</style>
