<script>
  import { onMount, tick, untrack } from 'svelte';
  import { hostName } from '@/names.js';
  import { shell, state as go } from '@/sdk/svelte.svelte.js';
  import { shortSaved as short, siteListFor, sitePasswordsPanel } from '@/sdk/sitePasswords.js';
  import { pushEscape } from '@/ui/escape.js';
  // The panel's styles, .ui-site-passwords and its parts.
  import '@/ui/SitePasswordsPanel.vue';

  // The site's saved passwords (docs/password-autofill.md, "The key, its panel and editing"),
  // as SitePasswordsPanel.vue is for the Vue shells: a row per login with Show, Copy and Edit,
  // and Manage passwords… at its foot. What each does is the sdk's (sitePasswords.js).
  // Escape or a press outside closes it (onclose), and Escape gives the keyboard back to the
  // key, marked data-site-passwords-key. It is the shell's own area; the caller places it.
  let { tab, onclose, class: cls = '' } = $props();
  const id = untrack(() => tab.id);

  let root = $state();
  const list = $derived(siteListFor(go, id));
  const site = $derived.by(() => {
    if (list) return list.site;
    try {
      return hostName(tab.url);
    } catch {
      return '';
    }
  });
  const heading = $derived(`Passwords for ${site}`);
  const who = (l) => l.username || site;

  const view = $state({ shown: {}, said: {}, editing: null });
  const panel = sitePasswordsPanel(id, view, {
    pushEscape,
    focusEdit: () => tick().then(() => root?.querySelector('.ui-site-passwords-edit input')?.focus()),
  });
  $effect(() => {
    const m = go.sitePasswordAnswer;
    untrack(() => panel.answer(m));
  });

  function manage() {
    panel.manage();
    onclose();
  }
  function outside(e) {
    if (!root?.contains(e.target) && !e.target.closest?.('[data-site-passwords-key]')) onclose();
  }
  function escape() {
    const key = document.querySelector('[data-site-passwords-key]');
    onclose();
    key?.focus();
  }

  onMount(() => {
    panel.open(go);
    const pop = pushEscape(escape);
    document.addEventListener('pointerdown', outside, true);
    root?.focus();
    return () => {
      pop();
      document.removeEventListener('pointerdown', outside, true);
      panel.close(go);
    };
  });

  // LineIcon's paths, as the Vue panel draws them.
  const icons = {
    eye: 'M2.5 12s3.5-6.5 9.5-6.5 9.5 6.5 9.5 6.5-3.5 6.5-9.5 6.5S2.5 12 2.5 12zM12 14.75a2.75 2.75 0 1 0 0-5.5 2.75 2.75 0 0 0 0 5.5z',
    eyeOff: 'M2.5 12s3.5-6.5 9.5-6.5 9.5 6.5 9.5 6.5-3.5 6.5-9.5 6.5S2.5 12 2.5 12zM12 14.75a2.75 2.75 0 1 0 0-5.5 2.75 2.75 0 0 0 0 5.5zM4.5 4.5l15 15',
    copy: 'M9 9h10.5v10.5H9zM15 9V4.5H4.5V15H9',
    edit: 'M5 19l1-4L15.5 5.5a2.1 2.1 0 0 1 3 3L9 18zM13.5 7.5l3 3',
  };
</script>

{#snippet icon(name)}
  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={icons[name]} /></svg>
{/snippet}

<div bind:this={root} use:shell class="ui-site-passwords {cls}" role="dialog" aria-label={heading} tabindex="-1">
  <h2 class="ui-site-passwords-head">{heading}</h2>
  {#if list?.check}<p class="ui-site-passwords-note">Showing or copying one asks for Touch ID or your password.</p>{/if}
  {#if list}
    <div class="ui-site-passwords-list">
      {#each list.logins as l (l.id)}
        {#if view.editing?.id === l.id}
          <form
            class="ui-site-passwords-edit"
            aria-label="Edit {who(l)}"
            onsubmit={(e) => {
              e.preventDefault();
              panel.saveEdit();
            }}
          >
            <label class="ui-site-passwords-label">
              <span>Username</span>
              <input bind:value={view.editing.username} class="text-field" type="text" spellcheck="false" autocapitalize="off" autocorrect="off" autocomplete="off" />
            </label>
            <label class="ui-site-passwords-label">
              <span>Password</span>
              <input bind:value={view.editing.password} class="text-field ui-site-passwords-mono" type="text" spellcheck="false" autocapitalize="off" autocorrect="off" autocomplete="off" />
            </label>
            {#if view.said[l.id]}<span class="secondary" class:ui-site-passwords-err={view.said[l.id].bad} role="status">{view.said[l.id].text}</span>{/if}
            <div class="ui-site-passwords-buttons">
              <button type="button" class="text-button" onclick={panel.stopEditing}>Cancel</button>
              <button type="submit" class="text-button primary" disabled={!view.editing.password}>Save</button>
            </div>
          </form>
        {:else}
          <div class="ui-site-passwords-row">
            <span class="ui-site-passwords-who">
              <span class="ui-site-passwords-name" class:none={!l.username} title={l.username}>{l.username || 'No username'}</span>
              {#if view.shown[l.id]}<span class="ui-site-passwords-secret">{view.shown[l.id]}</span>{:else}<span class="ui-site-passwords-dots" aria-hidden="true">••••••••••</span>{/if}
              {#if l.savedFor}<span class="secondary ui-site-passwords-name" title={l.savedFor}>saved for {short(l.savedFor)}</span>{/if}
              {#if view.said[l.id]}<span class="secondary" class:ui-site-passwords-err={view.said[l.id].bad} role="status">{view.said[l.id].text}</span>{/if}
            </span>
            <button type="button" class="icon-button" aria-label="{view.shown[l.id] ? 'Hide' : 'Show'} the password for {who(l)}" title={view.shown[l.id] ? 'Hide password' : 'Show password'} aria-pressed={!!view.shown[l.id]} onclick={() => panel.show(l)}>
              {@render icon(view.shown[l.id] ? 'eyeOff' : 'eye')}
            </button>
            <button type="button" class="icon-button" aria-label="Copy the password for {who(l)}" title="Copy password" onclick={() => panel.copy(l)}>
              {@render icon('copy')}
            </button>
            <button type="button" class="icon-button" aria-label="Edit {who(l)}" title="Edit password" onclick={() => panel.edit(l)}>
              {@render icon('edit')}
            </button>
          </div>
        {/if}
      {/each}
    </div>
  {/if}
  <hr class="ui-site-passwords-rule" />
  <button type="button" class="link ui-site-passwords-manage" onclick={manage}>Manage passwords…</button>
</div>
