<script>
  import { untrack } from 'svelte';
  import { siteName } from '@/names.js';
  import { state as go } from '@/sdk/svelte.svelte.js';
  import { answerInstall } from '@/sdk/webapps.js';
  import { letterIcon } from '@/ui/letterIcon.js';
  import Sheet from './Sheet.svelte';

  // Add to Home screen's question (docs/web-apps.md): the site's icon, the name beside it,
  // which can be changed, and under that whose site it is. Android then asks where the icon
  // goes, itself.
  // An icon that can't be had is the name's letter on the site's colour.
  let { ask } = $props();

  let name = $state(untrack(() => ask.name));
  const workspace = $derived(go.workspaces.length > 1 && go.workspaces.find((w) => w.id === ask.workspace));
  const icon = $derived(ask.drawn ? letterIcon(name || ask.name, ask.theme, go.tones.light['--accent']) : ask.icon);
  const title = $derived(`Add ${ask.name} to Home screen?`);
  const ready = $derived(!!icon && name.trim() !== '');

  function add(e) {
    e.preventDefault();
    if (ready) answerInstall(true, name.trim(), ask.drawn ? icon : '');
  }
</script>

<Sheet label={title} onclose={() => answerInstall(false)}>
  <form onsubmit={add}>
    <h2>{title}</h2>
    <div class="what">
      <label for="install-name">Name</label>
      {#if icon}<img class="icon" src={icon} alt="" />{:else}<span class="icon empty"></span>{/if}
      <input id="install-name" bind:value={name} enterkeyhint="done" autocomplete="off" />
      <p class="where">{siteName(ask.site)}{workspace ? ` · ${workspace.name}` : ''}</p>
    </div>
    <div class="buttons">
      <button type="button" class="outlined" onclick={() => answerInstall(false)}>Cancel</button>
      <button type="submit" class="primary" disabled={!ready}>Add</button>
    </div>
  </form>
</Sheet>

<style>
  h2 {
    margin: 0;
    padding: 4px 20px 12px;
    font-size: calc(16rem / 16);
    font-weight: 600;
    overflow-wrap: anywhere;
  }

  /* The icon beside the field; the field's words above and under it, lined up with it. */
  .what {
    display: grid;
    grid-template-columns: 48px minmax(0, 1fr);
    gap: 6px 16px;
    padding: 0 20px;
  }

  label,
  .where {
    grid-column: 2;
    margin: 0;
    font-size: calc(13rem / 16);
    color: var(--muted);
    overflow-wrap: anywhere;
  }

  .icon {
    width: 48px;
    height: 48px;
    border-radius: 10px;
  }

  .empty {
    background: var(--line);
  }

  input {
    width: 100%;
    height: 48px;
    box-sizing: border-box;
    padding: 0 12px;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--surface);
    color: var(--text);
    font: inherit;
    font-size: calc(15rem / 16);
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
    background: none;
    color: var(--text);
    font: inherit;
    font-size: calc(15rem / 16);
  }

  .buttons .outlined {
    border: 1px solid var(--line);
  }

  /* After .buttons button's font: inherit, which would take its weight back to 400. */
  .buttons .primary {
    background: var(--accent-fill);
    color: var(--on-accent);
    font-weight: 600;
  }

  .primary:disabled {
    opacity: 0.5;
  }
</style>
