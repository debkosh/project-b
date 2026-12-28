<script>
  import { answerExtensionPrompt, getExtensions, manageExtensions, partlyDetails, pressExtension } from '@/sdk/extensions.js';
  import { question, shell } from '@/sdk/svelte.svelte.js';
  import CanWords from '@/ui/CanWords.svelte';
  import Icon from './Icon.svelte';
  import Sheet from './Sheet.svelte';

  // The extensions, from the menu: a row each, which opens it, its settings at the row's end,
  // then the store and Manage extensions; and the install or removal prompt over the window. An
  // extension's popup is a sheet of the window's own (engine/android, ExtensionSheet.kt). The classes and labels
  // are what tools/drive_extensions.py finds them by (docs/shells.md).
  let { extensions, open, onclose } = $props();

  function modal(dialog) {
    dialog.showModal();
    // The safe answer first, not a line of sites that opens.
    dialog.querySelector('.answers button').focus();
  }
</script>

{#snippet icon(b)}
  {#if b.icon}<img src={b.icon} alt="" width="20" height="20" />{:else}<span class="letter">{b.name.slice(0, 1).toUpperCase()}</span>{/if}
{/snippet}

{#if open}
  <Sheet label="Extensions" {onclose}>
    <div class="pbx-menu" role="group" aria-label="Extensions menu">
      {#each extensions.buttons as b (b.id)}
        <div class="row">
          <button
            class="item pbx-action"
            class:pbx-open={extensions.popup === b.id}
            data-extension={b.id}
            disabled={!b.enabled}
            aria-label={b.title || b.name}
            onclick={(e) => { pressExtension(b.id, e.currentTarget); onclose(); }}
          >
            {@render icon(b)}
            <span class="name">{b.name}</span>
            {#if b.badge}<span class="pbx-badge">{b.badge.slice(0, 4)}</span>{/if}
          </button>
          <button class="more" aria-label="Settings for {b.name}" onclick={() => { onclose(); partlyDetails(b.id); }}><Icon name="settings" /></button>
        </div>
      {/each}
      {#if !extensions.buttons.length && extensions.installed}<p class="off">All extensions are off</p>{/if}
      {#if extensions.installed}<div class="rule" role="separator"></div>{/if}
      <button class="item" onclick={() => { onclose(); getExtensions(); }}><Icon name="plus" />Get extensions</button>
      <button class="item pbx-manage" onclick={() => { onclose(); manageExtensions(); }}><Icon name="extensions" />Manage extensions</button>
    </div>
  </Sheet>
{/if}

{#if extensions.prompt}
  {@const p = extensions.prompt}
  <div class="cover" use:shell>
    <dialog class="pbx-prompt" use:modal use:question={{ key: p.number }} oncancel={(e) => { e.preventDefault(); answerExtensionPrompt(p, false); }} aria-label={p.update || p.more ? `${p.name} asks for more${p.more ? ' permissions' : ''}` : `${p.remove ? 'Remove' : 'Add'} ${p.name}`}>
      <h2>{#if p.update || p.more}"{p.name}" asks for more{p.more ? ' permissions' : ''}{:else}{p.remove ? 'Remove' : 'Add'} "{p.name}"?{/if}</h2>
      {#if !p.remove}
        <p class="secondary">{p.more ? 'It also wants to:' : p.update ? `Version ${p.version} also wants:` : `Version ${p.version}`}</p>
        {#if p.file}<p class="secondary">From a file, not from the store</p>{/if}
        {#if p.can.length}
          <ul>{#each p.can as can (can.words)}<li><CanWords {can} /></li>{/each}</ul>
        {:else}
          <p class="secondary">No special access</p>
        {/if}
      {/if}
      <div class="answers">
        <button class="text-button" onclick={() => answerExtensionPrompt(p, false)}>{p.more ? "Don't allow" : p.update ? 'Keep off' : 'Cancel'}</button>
        <button class="text-button primary" onclick={() => answerExtensionPrompt(p, true)}>{p.update || p.more ? 'Allow' : p.remove ? 'Remove' : 'Add extension'}</button>
      </div>
    </dialog>
  </div>
{/if}

<style>
  .pbx-menu {
    display: flex;
    flex-direction: column;
    padding: 4px 0;
  }

  .row {
    display: flex;
    align-items: center;
  }

  .row > .item {
    flex: 1;
    min-width: 0;
  }

  .item {
    flex: none;
    display: flex;
    align-items: center;
    gap: 16px;
    height: 48px;
    padding: 0 20px;
    border: 0;
    background: none;
    color: var(--text);
    font-size: calc(14rem / 16);
    text-align: left;
  }

  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .pbx-open {
    background: var(--accent-soft);
  }

  .pbx-badge {
    padding: 0 4px;
    border-radius: 4px;
    background: var(--accent-fill);
    color: var(--on-accent);
    font-size: calc(9rem / 16);
    font-weight: 600;
    line-height: calc(14rem / 16);
  }

  .item:disabled {
    opacity: 0.4;
  }

  .item :global(svg),
  .more {
    color: var(--icon);
  }

  .more {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    margin-right: 4px;
    padding: 0;
    border: 0;
    background: none;
  }

  .off {
    margin: 0;
    padding: 14px 20px;
    color: var(--muted);
    font-size: calc(14rem / 16);
  }

  .rule {
    margin: 4px 0;
    border-top: 1px solid var(--line);
  }

  .letter {
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border-radius: 4px;
    background: var(--accent-fill);
    color: var(--on-accent);
    font-size: calc(12rem / 16);
    font-weight: 600;
  }

  .cover {
    position: absolute;
    inset: 0;
    z-index: 20;
  }

  dialog {
    width: min(360px, calc(100% - 32px));
    padding: 20px;
    border: 1px solid var(--line);
    border-radius: 16px;
    background: var(--surface);
    color: var(--text);
    box-shadow: var(--shadow-float);
  }

  dialog::backdrop {
    background: color-mix(in srgb, var(--bar) 70%, transparent);
  }

  h2 {
    margin: 0 0 8px;
    font-size: calc(15rem / 16);
    font-weight: 600;
  }

  ul {
    margin: 8px 0;
    padding-left: 20px;
    font-size: calc(13rem / 16);
  }

  /* A finger's least, 48px each way, as the sheet's rows. */
  .answers .text-button {
    min-width: 48px;
    height: 48px;
  }

  .answers {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
  }
</style>
