<script>
  // One thing an extension can do, in Go's words. When they have room for only some of its
  // sites, they open to every one, so nobody allows a site they can't see.
  let { can } = $props();
</script>

{#if can.sites}
  <details>
    <summary>{can.words}</summary>
    <ul>
      {#each can.sites as site (site)}<li>{site}</li>{/each}
    </ul>
  </details>
{:else}{can.words}{/if}

<style>
  summary {
    cursor: pointer;
  }

  ul {
    margin: 4px 0 0;
    padding: 0 0 0 16px;
    color: var(--muted);
    list-style: none;
  }
</style>
