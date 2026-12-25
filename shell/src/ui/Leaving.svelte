<script>
  import { tick } from 'svelte';
  import { pushEscape } from '@/ui/escape.js';
  import { OVER_ALL } from '@/ui/top.js';
  // The design system's dialog styles: .ui-dialog, its title and its buttons.
  import '@/ui/Dialog.vue';
  import LeavingLists from '@/ui/LeavingLists.svelte';
  import { keepsKeyboard, leavingAnswer } from '@/ui/leaving.js';
  import { focusPage, send, shell, state as go } from '@/sdk/svelte.svelte.js';

  // Leaving.vue for a Svelte shell: Go's one question before this window's pages close
  // together, or the app ends (docs/leave-site.md).
  const question = $derived(go.leaving);
  const id = $derived(question?.id);
  let card = $state();
  let stay = $state();
  let release;

  $effect(() => {
    if (!id) return;
    send({ t: 'focusShell' });
    tick().then(() => {
      if (!stay) return;
      stay.focus();
      release = keepsKeyboard(card, stay);
    });
    const pop = pushEscape(() => answer(false), OVER_ALL);
    return () => {
      pop();
      release?.();
    };
  });

  function answer(leave) {
    if (!question) return;
    send(leavingAnswer(question, leave));
    if (leave) return;
    const wanted = release?.();
    if (wanted) wanted.focus();
    else focusPage();
  }

  // Tab goes round the two buttons.
  function trap(e) {
    if (e.key !== 'Tab') return;
    const all = [...card.querySelectorAll('button')];
    e.preventDefault();
    all[(all.indexOf(document.activeElement) + 1) % all.length].focus();
  }
</script>

{#if question}
  <div class="leaving" use:shell role="presentation" onclick={(e) => e.target === e.currentTarget && answer(false)}>
    {#key question.id}
      <div bind:this={card} class="ui-dialog card" role="alertdialog" aria-modal="true" aria-label={question.title} aria-describedby="pb-leaving" tabindex="-1" onkeydown={trap}>
        <h2 class="ui-dialog-title">{question.title}</h2>
        <div id="pb-leaving"><LeavingLists lists={question.lists} /></div>
        <div class="ui-dialog-buttons">
          <button bind:this={stay} type="button" class="text-button stay" onclick={() => answer(false)}>{question.stay}</button>
          <button type="button" class="text-button primary" onclick={() => answer(true)}>{question.leave}</button>
        </div>
      </div>
    {/key}
  </div>
{/if}

<style>
/* Over the page's place, as a page's own dialog is (PageDialog.vue), and over one that waits
   there: it is about the whole window. */
.leaving {
  position: absolute;
  inset: 0;
  z-index: 6;
  display: grid;
  place-items: start center;
  grid-template-columns: minmax(0, 1fr);
  padding-top: 64px;
  background: var(--leaving-scrim, color-mix(in srgb, var(--bar) 70%, transparent));
}

.card {
  display: block;
  border-radius: var(--leaving-radius, 8px);
  box-shadow: var(--leaving-shadow, var(--shadow-float));
}

/* Return means Stay, so its ring shows however the question came, a press included. */
.stay:focus {
  outline: none;
  box-shadow: var(--focus-ring);
}

.card :global(.ui-dialog-buttons) {
  margin-top: 16px;
}
</style>
