<script>
  import { state as go } from '@/sdk/svelte.svelte.js';
  import { languageChoices, translateInto, translatePage } from '@/sdk/translate.js';
  import Sheet from './Sheet.svelte';

  // The page menu's Translate… (docs/translate.md, ux's mock): both languages to choose, From
  // and Into, each a row with its small label over the language, and Translate across the
  // sheet's foot. For any web page: the tab's languages when it has them, else the language
  // pages go into for both, for the person to change.
  let { tab, onclose } = $props();

  const fallback = translateInto(go);
  let from = $state(tab.translate?.from || fallback);
  let into = $state(tab.translate?.into || fallback);
  const choices = $derived(languageChoices(go.translateLanguages, from, into));

  function translate() {
    translatePage(tab.id, from, into);
    onclose();
  }
</script>

<Sheet label="Translate this page" {onclose}>
  <div class="body">
    <h2>Translate this page</h2>
    <label class="row">
      <small>From</small>
      <select bind:value={from} aria-label="From">
        {#each choices as c (c.value)}<option value={c.value}>{c.label}</option>{/each}
      </select>
    </label>
    <label class="row">
      <small>Into</small>
      <select bind:value={into} aria-label="Into">
        {#each choices as c (c.value)}<option value={c.value}>{c.label}</option>{/each}
      </select>
    </label>
    <button class="go" disabled={from === into} onclick={translate}>Translate</button>
  </div>
</Sheet>

<style>
  .body {
    padding: 0 16px 10px;
  }

  h2 {
    margin: 4px 0 6px;
    font-size: calc(16 * var(--capped-rem) / 16);
    font-weight: 600;
  }

  .row {
    display: flex;
    flex-direction: column;
    justify-content: center;
    min-height: 48px;
    border-bottom: 1px solid var(--line);
  }

  small {
    color: var(--muted);
    font-size: calc(12 * var(--capped-rem) / 16);
  }

  /* The language, the row's width, a chooser's arrow at its end. */
  select {
    appearance: none;
    width: 100%;
    height: calc(26 * var(--capped-rem) / 16);
    padding: 0 24px 0 0;
    border: 0;
    background:
      linear-gradient(45deg, transparent 50%, var(--icon) 50%) right 10px center / 5px 5px no-repeat,
      linear-gradient(135deg, var(--icon) 50%, transparent 50%) right 5px center / 5px 5px no-repeat;
    color: var(--text);
    font: inherit;
    font-size: calc(15 * var(--capped-rem) / 16);
  }

  select:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring-inset);
  }

  .go {
    width: 100%;
    height: 48px;
    margin-top: 14px;
    border: 0;
    border-radius: 12px;
    background: var(--accent-fill);
    color: var(--on-accent);
    font: inherit;
    font-size: calc(15 * var(--capped-rem) / 16);
    font-weight: 600;
  }

  .go:disabled {
    opacity: 0.5;
  }

  .go:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }
</style>
