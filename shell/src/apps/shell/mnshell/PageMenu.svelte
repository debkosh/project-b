<script>
  import { chooseContextItem, closeContextMenu, contextMenuPoint, focusPage, keyLabel, send, shell, state as go } from '@/sdk/svelte.svelte.js';
  import { tick } from 'svelte';
  import { pushEscape } from '@/ui/escape.js';
  // The design system's floating menu: .ui-menu and its items, and the right-click menu's
  // cover over the window.
  import '@/ui/RowMenu.vue';
  import '@/ui/ContextMenu.vue';

  // The right-click menu over a page (docs/daily-driver.md): Go's actions for what was
  // pressed on, in Go's order, a line between sections, a link's workspaces one item each. An
  // extension's items show in the menu's place, under a row that goes back, as Escape does then.
  // Up and Down move, Enter chooses, and Escape, a press outside it or the shell losing the
  // keyboard closes it, which Go hears unless an item was chosen.

  // Where the menu draws a line: between Go's groups, and inside one between these sections.
  const sections = { 'link.copy': 'keep', 'link.saveAs': 'keep', 'edit.undo': 'undo', 'edit.redo': 'undo' };
  // The key each action shows: the keymap's action it shares, or an edit's own.
  const keys = { 'page.back': 'nav.back', 'page.forward': 'nav.forward', 'page.reload': 'nav.reload', 'selection.copy': 'edit.copy' };

  const menu = $derived(go.contextMenu);
  // The menu last chosen from or closed, gone while Go takes it away.
  let done = $state(0);
  const open = $derived(!!menu && menu.id !== done);

  // The extension's row whose items show, of the menu it is in.
  let under = $state(null);
  const row = $derived(under?.menu === menu?.id ? menu?.actions.find((a) => a.id === under?.id) : null);

  const items = $derived.by(() => {
    if (row) return [{ title: row.from, enabled: true, back: true }, ...row.actions.map((a) => (a.type === 'separator' ? { separator: true } : a))];
    const out = [];
    let section = '';
    for (const a of menu?.actions || []) {
      const s = sections[a.id] || a.group;
      if (section && s !== section) out.push({ separator: true });
      section = s;
      if (a.actions && a.group !== 'extension') out.push(...a.actions.map((w) => ({ ...w, title: `Open Link in ${w.title}` })));
      else out.push({ ...a, key: keyLabel(go, a.id.startsWith('edit.') ? a.id : keys[a.id]) });
    }
    return out;
  });

  const label = $derived(!menu ? '' : menu.link ? 'Link' : menu.src ? 'Image' : menu.editable ? 'Text field' : menu.selection ? 'Selection' : 'Page');

  $effect(() => {
    if (open) return pushEscape(() => (row ? show(null) : close()));
  });

  function finish(tell) {
    done = menu.id;
    tell(menu);
    focusPage();
  }

  function choose(a, e) {
    if (a.back) show(null, e);
    else if (a.actions) show({ menu: menu.id, id: a.id }, e);
    else finish((m) => chooseContextItem(m, a.id));
  }

  // The rows change in the same menu, which stays inside the window. Its first has the keyboard,
  // unless the pointer chose: then the row under it is the one lit.
  let box = $state();
  function show(what, e) {
    under = what;
    tick().then(() => {
      if (!box) return;
      place(box);
      if (!e?.detail) box.querySelector('[role^=menuitem]')?.focus();
    });
  }
  const close = () => finish(closeContextMenu);

  // Shown, the menu goes to the press, flipped left or up to stay 4px inside the window,
  // and takes the keyboard, with no item chosen until a key or the pointer moves.
  function place(el) {
    const p = contextMenuPoint(menu);
    const r = el.getBoundingClientRect();
    el.style.left = `${p.x + r.width > innerWidth - 4 ? Math.max(4, p.x - r.width) : p.x}px`;
    el.style.top = `${p.y + r.height > innerHeight - 4 ? Math.max(4, p.y - r.height) : p.y}px`;
    send({ t: 'focusShell' });
    el.focus();
  }

  function onkeydown(e) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    e.preventDefault();
    const all = [...e.currentTarget.querySelectorAll('[role^=menuitem]:not(:disabled)')];
    const i = all.indexOf(document.activeElement);
    const by = e.key === 'ArrowDown' ? 1 : -1;
    all[i < 0 ? (by > 0 ? 0 : all.length - 1) : (i + by + all.length) % all.length]?.focus();
  }
</script>

<svelte:window onblur={() => open && close()} />

{#if open && items.length}
  {#key menu.id}
    <div class="ui-context-cover" use:shell role="presentation" onpointerdown={(e) => e.target === e.currentTarget && close()} oncontextmenu={(e) => e.preventDefault()}>
      <div bind:this={box} use:place class="ui-menu ui-context-menu menu" role="menu" tabindex="-1" aria-label={label} {onkeydown}>
        {#each items as a}
          {#if a.separator}
            <div class="ui-menu-separator" role="separator"></div>
          {:else}
            <button type="button" class="ui-menu-item" role={a.type ? 'menuitemcheckbox' : 'menuitem'} aria-checked={a.type ? !!a.checked : undefined} aria-haspopup={a.actions ? 'menu' : undefined} tabindex="-1" disabled={!a.enabled} onpointermove={(e) => e.currentTarget.focus()} title={a.from} aria-label={a.from && a.from !== a.title ? `${a.title}, ${a.from}` : undefined} onclick={(e) => choose(a, e)}>
              <span class="ui-menu-label">{a.back ? '‹ ' : ''}{a.title}</span>
              {#if a.icon}<img class="from" src={a.icon} alt="" width="16" height="16" />{:else if a.from}<span class="ui-menu-letter from" aria-hidden="true">{a.from.slice(0, 1).toUpperCase()}</span>{/if}
              {#if a.actions}<span class="ui-menu-key" aria-hidden="true">›</span>{:else if a.checked}<span class="ui-menu-key" aria-hidden="true">✓</span>{/if}
              {#if a.key}<span class="ui-menu-key">{a.key}</span>{/if}
            </button>
          {/if}
        {/each}
      </div>
    </div>
  {/key}
{/if}

<style>
  /* The design system's menu, square and flat, as everything here is. */
  .menu,
  .menu .ui-menu-item {
    border-radius: 0;
  }

  .from {
    flex: none;
  }

  .menu {
    box-shadow: none;
  }
</style>
