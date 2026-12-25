<script>
  import { pushEscape } from '@/ui/escape.js';
  import { OVER_ALL } from '@/ui/top.js';
  import { over } from './over.js';

  // Go's question before a big folder's Open all (docs/bookmark-folders.md, Open all): a
  // small dialog over the shell in Go's words, as a held folder's Delete asks, with Cancel
  // and Go's Open all. The back key and Escape are Cancel. onanswer gets true or false.
  let { ask, onanswer } = $props();
  $effect(() => pushEscape(() => onanswer(false), OVER_ALL));
</script>

<dialog use:over={OVER_ALL} aria-label={ask.title} oncancel={(e) => { e.preventDefault(); onanswer(false); }}>
  <h2>{ask.title}</h2>
  <p>{ask.line}</p>
  <div class="ask">
    <button class="text-button" onclick={() => onanswer(false)}>Cancel</button>
    <button class="text-button primary" onclick={() => onanswer(true)}>{ask.yes}</button>
  </div>
</dialog>

<style>
  dialog {
    outline: none;
    width: min(320px, calc(100% - 32px));
    padding: 20px;
    border: 1px solid var(--line);
    border-radius: 16px;
    background: var(--surface);
    color: var(--text);
    box-shadow: var(--shadow-float);
  }

  /* A finger's least, 48px each way, as the sheet's rows. */
  .ask button {
    min-width: 48px;
    min-height: 48px;
    padding: 0 16px;
  }

  dialog::backdrop {
    background: color-mix(in srgb, var(--bar) 70%, transparent);
  }

  h2 {
    margin: 0;
    font-size: calc(15rem / 16);
    font-weight: 600;
  }

  p {
    margin: 8px 0 0;
    color: var(--muted);
    font-size: calc(14rem / 16);
  }

  .ask {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  button:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring-inset);
  }
</style>
