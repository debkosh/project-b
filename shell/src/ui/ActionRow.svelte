<script>
  import { paint } from '@/ui/hues.js';

  // ActionRow.vue for a Svelte shell. No tag under a heading that says Actions.
  let { row, tag = true } = $props();
</script>

<span class="ui-action">
  <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M9 2 4 9h4l-1 5 5-7H8z" /></svg>
  <span class="ui-action-words">
    <span class="ui-action-name">{row.title.slice(0, row.title.length - (row.place || '').length)}{#if row.place}<i style:background={paint(row.color)}></i>{/if}{row.place}</span>
    {#if row.note}<span class="ui-action-note">{row.note}</span>{/if}
  </span>
  {#if tag}<span class="ui-action-tag">Action</span>{/if}
  {#if row.detail}<span class="ui-action-key">{row.detail}</span>{/if}
</span>
