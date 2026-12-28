<script>
  import { allowExtension, answerExtensionPrompt, askRemove, dismissExtensionPrompt, dismissMarked, dismissPartly, dismissRefused, isTyping, keepOff, laterMarked, manageExtensions, markWords, offFor, partlyDetails, partlyWords, pinExtension, pressExtension, turnOnAnyway } from '@/sdk/extensions.js';
  import { takeKeyboard } from '@/sdk/keyboard.js';
  import { focusPage, question, shell } from '@/sdk/svelte.svelte.js';
  import CanWords from '@/ui/CanWords.svelte';

  // The extensions, from extensions, the SDK's state.extensions: a button for each pinned
  // one, then Extensions, whose menu lists those that are on to open, pin or unpin, and
  // Manage extensions; and the install or removal prompt over the window. With none
  // installed there is only the prompt, which the first one asks with. The classes and
  // labels are what tools/drive_extensions.py finds them by (docs/shells.md).
  let { extensions } = $props();
  // Those whose question, an update's or the store's mark's, the person hasn't answered, which the button's dot and name
  // tell. One they said no to keeps its row in the menu, and calls for nothing.
  let waiting = $derived((extensions?.asking || []).filter((a) => !a.answered).length);
  let name = $derived(waiting ? `Extensions, ${waiting} ${waiting === 1 ? 'is' : 'are'} waiting for you` : 'Extensions');
  // Whether the menu is open: until Escape, a choice in it, or its button again.
  let menu = $state(false);
  // The Extensions button: a popup opened from the menu opens under it.
  let opener = $state();
  // The last one removed takes the menu with it, so the next one's button comes back shut.
  $effect(() => {
    if (!extensions?.installed) menu = false;
  });

  function open(id) {
    menu = false;
    pressExtension(id, opener);
  }

  // The question of one that is off for its update or the store's word, over the window.
  function allow(id) {
    menu = false;
    allowExtension(id);
  }

  function manage() {
    menu = false;
    manageExtensions();
  }

  // A question has the keyboard while it is up; the page gets it back.
  function modal(dialog) {
    dialog.showModal();
    takeKeyboard(dialog.querySelector('.answers button'));
    return { destroy: focusPage };
  }

  // The question about one the store marked: Keep off has the keyboard. One nobody asked for
  // waits while someone types.
  function markedQuestion(dialog) {
    if (extensions.marked.unasked && isTyping()) {
      laterMarked();
      return;
    }
    dialog.showModal();
    takeKeyboard(dialog.querySelector('.primary'));
    return { destroy: focusPage };
  }

  // The word on one just added that doesn't fully work: its OK has the keyboard. Not to someone
  // typing, as Settings' row says it too.
  function word(dialog) {
    if (isTyping()) {
      dismissPartly();
      return;
    }
    dialog.showModal();
    takeKeyboard(dialog.querySelector('.primary'));
    return { destroy: focusPage };
  }

  // Escape closes the prompt with no answer, and Go takes it away.
  function cancel(e) {
    e.preventDefault();
    dismissExtensionPrompt();
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (menu = false)} />

{#snippet icon(b)}
  {#if b.icon}<img src={b.icon} alt="" width="16" height="16" />{:else}<span class="letter">{b.name.slice(0, 1).toUpperCase()}</span>{/if}
{/snippet}

{#if extensions?.installed}
  {#each extensions.buttons.filter((b) => b.pinned) as b (b.id)}
    <button
      class="btn pbx-action"
      class:pbx-open={extensions.popup === b.id}
      data-extension={b.id}
      disabled={!b.enabled}
      aria-label={b.title || b.name}
      title={b.title || b.name}
      onclick={(e) => pressExtension(b.id, e.currentTarget)}
    >
      {@render icon(b)}
      {#if b.badge}
        <span class="pbx-badge" style:background={b.badgeColor || null} style:color={b.badgeTextColor || null}>{b.badge.slice(0, 4)}</span>
      {/if}
    </button>
  {/each}
  <span class="anchor">
    <button bind:this={opener} class="btn" class:pbx-open={menu} aria-label={name} title={name} aria-expanded={menu} onclick={() => (menu = !menu)}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linejoin="round"><path d="M20.5 11H19V7a2 2 0 0 0-2-2h-4V3.5a2.5 2.5 0 0 0-5 0V5H4a2 2 0 0 0-2 2v3.8h1.5a2.7 2.7 0 0 1 0 5.4H2V20a2 2 0 0 0 2 2h3.8v-1.5a2.7 2.7 0 0 1 5.4 0V22H17a2 2 0 0 0 2-2v-4h1.5a2.5 2.5 0 0 0 0-5Z" /></svg>
      {#if waiting}<span class="dot"></span>{/if}
    </button>
    {#if menu}
      <div class="pbx-menu ui-hang" use:shell role="group" aria-label="Extensions menu">
        <div class="list">
          {#each extensions.buttons as b (b.id)}
            <div class="row">
              <button class="item" disabled={!b.enabled} onclick={() => open(b.id)}>
                {@render icon(b)}
                <span class="name">{b.name}</span>
              </button>
              <button class="pin" class:on={b.pinned} aria-label="{b.pinned ? 'Unpin' : 'Pin'} {b.name}" title={b.pinned ? 'Unpin from the toolbar' : 'Pin to the toolbar'} onclick={() => pinExtension(b.id, !b.pinned)}>
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 3.5h8" /><path d="M10 3.5h4v5.5l3.5 4.5h-11L10 9z" fill={b.pinned ? 'currentColor' : 'none'} /><path d="M12 13.5v7" /></svg>
              </button>
            </div>
          {/each}
          {#each extensions.asking as a (a.id)}
            <button class="item asking" onclick={() => allow(a.id)}>
              {@render icon(a)}
              <span class="lines">
                <span class="name">{a.name}</span>
                <span class="asks">{a.mark ? offFor(a.mark) : 'Asks for more permissions'}</span>
              </span>
            </button>
          {/each}
          {#if !extensions.buttons.length && !extensions.asking.length}<p class="off">All extensions are off</p>{/if}
        </div>
        <button class="item pbx-manage" onclick={manage}>Manage extensions</button>
      </div>
    {/if}
  </span>
{/if}
{#if extensions?.prompt}
  {@const p = extensions.prompt}
  <!-- The cover makes the whole window the shell's while it asks, so no press reaches the
       page. -->
  <div class="pbx-cover" use:shell>
    <dialog class="pbx-prompt" use:modal use:question={{ key: p.number }} oncancel={cancel} aria-label={p.update || p.more ? `${p.name} asks for more${p.more ? ' permissions' : ''}` : `${p.remove ? 'Remove' : 'Add'} ${p.name}`}>
      <h2>{#if p.update || p.more}"{p.name}" asks for more{p.more ? ' permissions' : ''}{:else}{p.remove ? 'Remove' : 'Add'} "{p.name}"?{/if}</h2>
      {#if !p.remove}
        <p>{p.more ? 'It also wants to:' : `Version ${p.version}${p.update ? ' also wants:' : ''}`}</p>
        {#if p.file}<p class="file">From a file, not from the store</p>{/if}
        {#if p.can.length}
          <ul>
            {#each p.can as can (can.words)}<li><CanWords {can} /></li>{/each}
          </ul>
        {:else}
          <p>No special access</p>
        {/if}
      {/if}
      <div class="answers">
        <button class="words" onclick={() => answerExtensionPrompt(p, false)}>{p.more ? "Don't allow" : p.update ? 'Keep off' : 'Cancel'}</button>
        <button class="words primary" onclick={() => answerExtensionPrompt(p, true)}>{p.update || p.more ? 'Allow' : p.remove ? 'Remove' : 'Add extension'}</button>
      </div>
    </dialog>
  </div>
{:else if extensions?.refused}
  {@const r = extensions.refused}
  <div class="pbx-cover" use:shell>
    <dialog class="pbx-prompt" use:modal oncancel={(e) => { e.preventDefault(); dismissRefused(); }} aria-label={`Couldn't add ${r.name}`}>
      <h2>Couldn't add "{r.name}"</h2>
      <p>{r.why}</p>
      <div class="answers">
        <button class="words primary" onclick={dismissRefused}>OK</button>
      </div>
    </dialog>
  </div>
{:else if extensions?.marked}
  {@const m = extensions.marked}
  <div class="pbx-cover" use:shell>
    {#key m.id}
      <dialog class="pbx-prompt" use:markedQuestion use:question={{ key: m.id }} oncancel={(e) => { e.preventDefault(); dismissMarked(); }} aria-label={`"${m.name}" was turned off`}>
        <h2>"{m.name}" was turned off</h2>
        <p>{markWords(m)}</p>
        <div class="answers">
          {#if m.anyway}<button class="words anyway" onclick={turnOnAnyway}>Turn on anyway</button>{/if}
          <button class="words" onclick={askRemove}>Remove</button>
          <button class="words primary" onclick={keepOff}>Keep off</button>
        </div>
      </dialog>
    {/key}
  </div>
{:else if extensions?.partly}
  {@const p = extensions.partly}
  <div class="pbx-cover" use:shell>
    <dialog class="pbx-prompt" use:word oncancel={(e) => { e.preventDefault(); dismissPartly(); }} aria-label={`Added ${p.name}`}>
      <h2>Added "{p.name}"</h2>
      <p>{partlyWords(p)}</p>
      <div class="answers">
        <button class="words" onclick={() => partlyDetails(p.id)}>Details</button>
        <button class="words primary" onclick={dismissPartly}>OK</button>
      </div>
    </dialog>
  </div>
{/if}

<style>
  img,
  .letter {
    display: block;
    flex: none;
    width: 16px;
    height: 16px;
  }

  .letter {
    display: grid;
    place-items: center;
    background: var(--accent-fill);
    color: var(--on-accent);
    font: 600 10px/1 var(--sans);
  }

  .pbx-action {
    position: relative;
  }

  /* A button whose popup is open, or Extensions with its menu open, stays pressed. */
  .pbx-open,
  .pbx-open:hover:not(:disabled) {
    background: var(--accent-soft);
  }

  .pbx-badge {
    position: absolute;
    right: 1px;
    bottom: 2px;
    min-width: 8px;
    height: 12px;
    padding: 0 2px;
    background: var(--accent-fill);
    color: var(--on-accent);
    font: 600 9px/12px var(--sans);
    text-align: center;
    pointer-events: none;
  }

  .anchor {
    position: relative;
    anchor-name: --puzzle;
  }

  /* A plain panel under the toolbar, at its right. */
  .pbx-menu {
    top: calc(anchor(--puzzle bottom) + 5px);
    right: anchor(--puzzle right);
    display: flex;
    flex-direction: column;
    width: 280px;
    background: var(--surface);
    border: 1px solid var(--line);
  }

  /* What scrolls, over Manage extensions. */
  .list {
    min-height: 32px;
    overflow-y: auto;
    overscroll-behavior: contain;
  }

  .row {
    display: flex;
  }

  .item {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 12px;
    border: 0;
    background: none;
    color: var(--text);
    font: 13px/1 var(--sans);
    text-align: left;
  }

  .item:disabled {
    opacity: 0.4;
  }

  .name {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  /* One whose update waits for an answer: its name over why. */
  .asking {
    width: 100%;
    height: 44px;
  }

  .lines {
    min-width: 0;
    display: grid;
    gap: 4px;
  }

  .asks {
    color: var(--muted);
    font-size: 12px;
  }

  /* On Extensions while an update waits for an answer. */
  .dot {
    position: absolute;
    top: 3px;
    right: 3px;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--accent);
    pointer-events: none;
  }

  .pin {
    flex: none;
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--icon);
  }

  .pin svg {
    width: 14px;
    height: 14px;
  }

  .pin.on {
    color: var(--accent);
  }

  .item:hover:not(:disabled),
  .pin:hover {
    background: var(--accent-tint);
  }

  .item:focus-visible,
  .pin:focus-visible {
    outline: none;
    box-shadow: inset 0 0 0 1px var(--accent);
  }

  .off {
    margin: 0;
    padding: 8px 12px;
    font-size: 13px;
  }

  .pbx-manage {
    flex: none;
    width: 100%;
    border-top: 1px solid var(--line);
  }

  .pbx-cover {
    position: fixed;
    inset: 0;
  }

  .pbx-prompt {
    width: 360px;
    padding: 20px;
    box-sizing: border-box;
    border: 1px solid var(--line);
    background: var(--surface);
    color: var(--text);
    font: 13px/1.4 var(--sans);
  }

  .pbx-prompt::backdrop {
    background: color-mix(in srgb, var(--bar) 70%, transparent);
  }

  h2 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
  }

  p {
    margin: 4px 0 0;
    color: var(--muted);
    font-size: 12px;
  }

  .file {
    color: var(--text);
  }

  .anyway {
    margin-right: auto;
    border-color: transparent;
    color: var(--muted);
  }

  ul {
    max-height: 160px;
    margin: 12px 0 0;
    padding: 4px 0;
    list-style: none;
    overflow: auto;
    border: 1px solid var(--line);
  }

  li {
    padding: 4px 12px;
    overflow-wrap: anywhere;
  }

  .answers {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  /* On the prompt's surface, as in the menu, hover is the accent's tint. */
  .answers .words:hover:not(.primary) {
    background: var(--accent-tint);
  }
</style>
