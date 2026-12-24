<script>
  import { fileParts, tileOf } from './leaving.js';
  import './leaving.css';

  // LeavingLists.vue for a Svelte shell.
  let { lists } = $props();
</script>

{#each lists as l (l.kind)}
  <section class="leaving-list" data-kind={l.kind}>
    <p>{l.line}</p>
    <ul>
      {#each l.items as row, i (i)}
        <li>
          {#if l.kind === 'pages'}
            {#if row.icon}<img src={row.icon} alt="" />{:else}<span class="tile" aria-hidden="true" style={tileOf(row).style}>{tileOf(row).letter}</span>{/if}
            <span class="name" title={row.name}>{row.name}</span>
          {:else}
            <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 2v8M4.5 7 8 10.5 11.5 7M3 13.5h10" /></svg>
            <span class="file" title={row.name}><span>{fileParts(row.name)[0]}</span><span>{fileParts(row.name)[1]}</span></span>
          {/if}
          {#if row.note}<span class="note">{row.note}</span>{/if}
        </li>
      {/each}
      {#if l.more}<li class="more">{l.more}</li>{/if}
      {#each l.others || [] as o (o.name)}<li class="more">{o.name}</li>{/each}
    </ul>
  </section>
{/each}

<style>
  p {
    margin: 0;
    color: var(--muted);
  }
</style>
