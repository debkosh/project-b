<script>
  import { foldersFor, moveBookmark } from '@/sdk/svelte.svelte.js';
  import FolderPicker from './FolderPicker.svelte';
  import Sheet from './Sheet.svelte';

  // A held folder's Move to… (docs/shells.md, What a hold gives): the folders it can go
  // into, the one it is in chosen, as the star's panel lists them, without the folder
  // itself and those it holds. Move puts it first in the one chosen, and waits for a
  // folder other than the one it is in. The back key, a tap outside, a swipe down or Cancel
  // leaves it where it is. Cancel and Move are the sheet's foot, whole under the folders,
  // which alone scroll.
  let { entry, list, onclose } = $props();

  let parent = $state(entry.parent);
  const places = $derived(foldersFor(list, entry.id));
  const heading = $derived(`Move “${entry.title}” to`);

  function move(e) {
    e.preventDefault();
    moveBookmark(entry.id, parent);
    onclose();
  }
</script>

<Sheet label={heading} {onclose}>
  <form id="move-form" onsubmit={move}>
    <h2 id="move-to">{heading}</h2>
    <FolderPicker {places} bind:value={parent} labelledby="move-to" />
  </form>
  {#snippet foot()}
    <div class="buttons">
      <button type="button" class="quiet" onclick={onclose}>Cancel</button>
      <button type="submit" form="move-form" class="primary" disabled={parent === entry.parent}>Move</button>
    </div>
  {/snippet}
</Sheet>

<style>
  h2 {
    margin: 0;
    padding: 4px 20px 12px;
    overflow: hidden;
    font-size: calc(16rem / 16);
    font-weight: 600;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    padding: 12px 20px 4px;
  }
  .buttons button {
    min-height: 48px;
    min-width: 48px;
    padding: 0 18px;
    border: 0;
    border-radius: 10px;
    font: inherit;
    font-size: calc(15rem / 16);
  }
  .quiet {
    background: none;
    color: var(--muted);
  }
  /* After .buttons button's font: inherit, which would take its weight back to 400. */
  .buttons .primary {
    background: var(--accent-fill);
    color: var(--on-accent);
    font-weight: 600;
  }
  .buttons .primary:disabled {
    opacity: 0.5;
  }
</style>
