<script>
  import { onMount } from 'svelte';
  import { question, shell, state as go } from '@/sdk/svelte.svelte.js';
  import { answerSave, savedShown, saveTitle, savesAsUpdate, showSaved } from '@/sdk/passwords.js';
  import { pushEscape } from '@/ui/escape.js';
  // The panel's styles, .ui-password-save and its parts.
  import '@/ui/PasswordSavePanel.vue';

  // The offer to save a password (docs/password-autofill.md), as PasswordSavePanel.vue is
  // for the Vue shells: the username in a field the person may correct, the password as
  // dots, which Show shows as they typed it, and Save or Update, Not now, and Never for this
  // site. Save has the focus, so Enter saves, after the first half second, in which nothing on
  // it takes a press (sdk/question.js); Enter in the field saves too. Escape or
  // a press outside only closes it (onclose): the offer waits at the shell's key, marked
  // data-password-key, which brings it back. It is the shell's own area; the caller places it.
  let { offer, onclose, class: cls = '' } = $props();

  let root = $state();
  let primary = $state();
  let showing = $state(false);
  // The name Go offers, to correct: the panel is made again for each offer.
  // svelte-ignore state_referenced_locally
  let username = $state(offer.username);
  const shown = $derived(savedShown(go, offer));
  const update = $derived(savesAsUpdate(offer, username));
  const title = $derived(saveTitle(offer, username));

  // The answer carries the name in the field, which Save saves under, changed or not.
  function answer(choice) {
    answerSave(offer, choice, username);
    onclose();
  }
  function show() {
    showing = !showing;
    if (showing && !shown) showSaved(offer);
  }
  function outside(e) {
    if (!root?.contains(e.target) && !e.target.closest?.('[data-password-key]')) onclose();
  }

  onMount(() => {
    const pop = pushEscape(() => onclose());
    document.addEventListener('pointerdown', outside, true);
    primary?.focus();
    return () => {
      pop();
      document.removeEventListener('pointerdown', outside, true);
    };
  });
</script>

<!-- A form, so Enter saves; a dialog, as the Vue panel is. -->
<!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
<form
  bind:this={root}
  use:shell
  use:question={{ key: offer.id }}
  class="ui-password-save {cls}"
  role="dialog"
  aria-label={title}
  onsubmit={(e) => {
    e.preventDefault();
    e.stopPropagation();
    answer('save');
  }}
>
  <h2 class="ui-password-save-head">{title}</h2>
  <p class="ui-password-save-site">For <b>{offer.site}</b></p>
  <label class="ui-password-save-label">
    <span>Username</span>
    <input bind:value={username} class="text-field" type="text" spellcheck="false" autocapitalize="off" autocorrect="off" autocomplete="off" />
  </label>
  <div class="ui-password-save-label">
    <span>Password</span>
    <div class="ui-password-save-row">
      <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M5 7V5a3 3 0 0 1 6 0v2M3.75 7h8.5v6.5h-8.5z" />
      </svg>
      <span class="ui-password-save-value" class:secret={showing && shown}>{showing && shown ? shown : '••••••••'}</span>
      <button type="button" class="text-button quiet ui-password-save-show" aria-label={showing ? 'Hide the password' : 'Show the password'} onclick={show}>{showing ? 'Hide' : 'Show'}</button>
    </div>
  </div>
  <div class="ui-password-save-buttons">
    <button type="button" class="text-button quiet never" onclick={() => answer('never')}>Never for this site</button>
    <button type="button" class="text-button" onclick={() => answer('dismiss')}>Not now</button>
    <button bind:this={primary} type="submit" class="text-button primary">{update ? 'Update' : 'Save'}</button>
  </div>
</form>
