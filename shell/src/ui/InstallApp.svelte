<script>
  import { tick, untrack } from 'svelte';
  import { pushEscape } from '@/ui/escape.js';
  // The design system's dialog styles: .ui-dialog, its title and its buttons.
  import '@/ui/Dialog.vue';
  import { siteName } from '@/names.js';
  import { focusPage, send, shell, state as go } from '@/sdk/svelte.svelte.js';
  import { answerInstall } from '@/sdk/webapps.js';

  // InstallApp.vue for a Svelte shell: Go's question before the page of a tab is installed as
  // an app, in the box that holds that tab's page.
  let { tab } = $props();

  const ask = $derived(go.installApp?.tab === tab ? go.installApp : null);
  const on = $derived(ask !== null);
  const workspace = $derived(go.workspaces.length > 1 && go.workspaces.find((w) => w.id === ask?.workspace));
  let name = $state('');
  let field = $state();
  const ready = $derived(!!ask?.icon && name.trim() !== '');

  $effect(() => {
    if (!on) return;
    name = untrack(() => ask.name);
    send({ t: 'focusShell' });
    tick().then(() => {
      field?.focus();
      field?.select();
    });
    return pushEscape(() => answer(false));
  });

  function answer(yes) {
    if (yes && !ready) return;
    answerInstall(yes, name.trim());
    if (!yes) focusPage();
  }

  function enter(e) {
    if (e.key !== 'Enter') return;
    e.preventDefault();
    answer(true);
  }
</script>

{#if ask}
  <div use:shell class="install-app">
    <div class="ui-dialog card" role="dialog" aria-modal="true" aria-label={`Install ${ask.name}?`}>
      <h2 class="ui-dialog-title">Install {ask.name}?</h2>
      <div class="what">
        {#if ask.icon}<img class="icon" src={ask.icon} alt="" />{:else}<span class="icon empty"></span>{/if}
        <div class="words">
          <label for="pb-install-name">Name</label>
          <input id="pb-install-name" bind:this={field} bind:value={name} class="text-field" type="text" spellcheck="false" onkeydown={enter} />
          <p class="where">{siteName(ask.site)}{workspace ? ` · ${workspace.name}` : ''}</p>
        </div>
      </div>
      {#if ask.failed}<p class="failed" role="alert">Its icon didn’t load, so it can’t be installed. Try again later.</p>{/if}
      <div class="ui-dialog-buttons">
        <button type="button" class="text-button" onclick={() => answer(false)}>Cancel</button>
        <button type="button" class="text-button primary" disabled={!ready} onclick={() => answer(true)}>Install</button>
      </div>
    </div>
  </div>
{/if}

<style>
/* Over the page's place, as a page's own dialog is (PageDialog.vue). */
.install-app {
  position: absolute;
  inset: 0;
  z-index: 5;
  display: grid;
  place-items: start center;
  padding-top: 64px;
  background: color-mix(in srgb, var(--bar) 70%, transparent);
}

.card {
  display: block;
}

.what {
  display: flex;
  align-items: center;
  gap: 12px;
}

.icon {
  flex: none;
  width: 48px;
  height: 48px;
  border-radius: 10px;
  object-fit: contain;
}

/* The icon's place until it has come. */
.icon.empty {
  background: var(--accent-tint);
}

.words {
  flex: 1;
  min-width: 0;
  font-size: calc(13rem / 16);
}

.words label,
.where {
  display: block;
  margin: 0;
  color: var(--muted);
  font-size: calc(12rem / 16);
  line-height: 1.4;
}

.words .text-field {
  width: 100%;
  margin: 4px 0;
  box-sizing: border-box;
}

.where {
  overflow-wrap: anywhere;
}

.failed {
  margin: 12px 0 0;
  color: var(--danger);
  font-size: calc(13rem / 16);
  line-height: 1.4;
}

.card :global(.ui-dialog-buttons) {
  margin-top: 16px;
}
</style>
