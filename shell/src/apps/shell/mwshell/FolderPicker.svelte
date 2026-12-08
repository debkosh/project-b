<script>
  import Icon from './Icon.svelte';
  import { folderMark, tints } from '@/ui/tint.js';

  // The folders something can go into, one chosen: the star's panel's and a held folder's
  // Move to…. places is each {id, title, depth}, value the chosen one's id, and labelledby
  // the id of the words over it. The chosen one has a tick at its end as well as its tint,
  // which is faint in dark and a colour alone.
  let { places, value = $bindable(), labelledby } = $props();
</script>

<!-- Each folder is its whole 48px row, a radio by its role, named by its title: a
     hidden radio input reached Android's accessibility tree as a 1px radio with no name
     and no state (docs/fragility.md, "The phone's star and folders with no names"). -->
<div class="folders" role="radiogroup" aria-labelledby={labelledby}>
  {#each places as f (f.id)}
    <button type="button" class="folder" class:on={value === f.id} role="radio" aria-checked={value === f.id} style:padding-left="{20 + f.depth * 20}px" onclick={() => (value = f.id)}>
      <span class="tint" style:color={f.id ? ($tints, folderMark(f.id)) : undefined}><Icon name="folder" /></span>
      <span class="title">{f.title}</span>
      {#if value === f.id}<span class="tick" aria-hidden="true">✓</span>{/if}
    </button>
  {/each}
</div>

<style>
  .folders {
    max-height: 40vh;
    overflow-y: auto;
    border-top: 1px solid var(--line);
    border-bottom: 1px solid var(--line);
  }
  .folder {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 48px;
    padding-right: 20px;
    border: 0;
    background: none;
    font: inherit;
    font-size: calc(15rem / 16);
    text-align: left;
    color: var(--text);
  }
  .folder :global(svg) {
    flex: none;
    color: var(--icon);
  }
  .folder span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .folder.on {
    background: var(--accent-soft);
    font-weight: 600;
  }
  .folder .title {
    flex: 1;
  }
  .folder .tick {
    flex: none;
    color: var(--accent);
  }

  /* A folder's icon in its folder's colour, laid out as the icon alone. */
  .tint {
    display: contents;
  }
</style>
