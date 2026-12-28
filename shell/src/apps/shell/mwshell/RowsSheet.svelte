<script>
  import { onMount } from 'svelte';
  import { pushEscape } from '@/ui/escape.js';
  import Icon from './Icon.svelte';
  import Sheet from './Sheet.svelte';
  import { OVER_ALL } from '@/ui/top.js';
  import { over } from './over.js';

  // A held thing's sheet that is not a page's: its name on top, then its rows, each acting
  // and closing the sheet. A row with ask asks first, in a small dialog over the sheet
  // ({ title, yes }); a row with name turns the sheet into a field for a new name
  // ({ value, onsave }), saved on Enter or Save, at once when it is the only row; one with empty
  // may be saved empty, and says in grey what that gives back. label names the sheet for a screen reader.
  // A row's note is a line under its label, as what Paste and go will open; a long one gives
  // way to where, which says where it goes, "in a new tab".
  // head is its name, and sub, when given, an address under it, as the link sheet's head.
  let { label, head = '', sub = '', rows, onclose } = $props();
  let asking = $state(null);
  let naming = $state(null);
  let name = $state('');
  let field = $state();

  function run(row) {
    if (row.ask) asking = row;
    else if (row.name) {
      naming = row;
      name = row.name.value;
      queueMicrotask(() => {
        field?.focus();
        field?.select();
      });
    } else {
      onclose();
      row.run();
    }
  }

  onMount(() => rows.length === 1 && rows[0].name && run(rows[0]));

  function save() {
    const value = name.trim();
    if ((value || 'empty' in naming.name) && value !== naming.name.value) naming.name.onsave(value);
    onclose();
  }

  function escapes() {
    return { destroy: pushEscape(() => (asking = null), OVER_ALL) };
  }
</script>

<Sheet {label} {onclose}>
  {#if head && sub}
    <div class="label named"><span class="name-line">{head}</span><span>{sub}</span></div>
  {:else if head}
    <div class="label">{head}</div>
  {/if}
  {#if naming}
    <form class="naming" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <input bind:this={field} class="text-field" aria-label={naming.label} placeholder={naming.name.empty || 'Name'} bind:value={name} autocomplete="off" enterkeyhint="done" />
      <div class="answers">
        <button type="button" class="text-button" onclick={onclose}>Cancel</button>
        <button type="submit" class="text-button" disabled={!name.trim() && !('empty' in naming.name)}>Save</button>
      </div>
    </form>
  {:else}
    <div class="rows" role="menu" aria-label={head || label}>
      {#each rows as row (row.key ?? row.label)}
        <button class="row" class:danger={row.danger} role="menuitem" aria-current={row.current ? 'page' : undefined} onclick={() => run(row)}>
          {#if row.icon}<Icon name={row.icon} />{:else if row.dot}<span class="dot" style:background={row.dot}></span>{:else if !row.flush}<span class="blank"></span>{/if}
          {#if row.note}
            <span class="lines"><span class="name">{row.label}</span><span class="note"><span class="note-text">{row.note}</span>{#if row.where}<span class="where">&nbsp;· {row.where}</span>{/if}</span></span>
          {:else}
            <span class="name">{row.label}</span>
          {/if}
          {#if row.detail}<span class="detail" class:whole={row.flush}>{row.detail}</span>{/if}
          {#if row.current}<span class="tick" aria-hidden="true">✓</span>{/if}
        </button>
      {/each}
    </div>
  {/if}
</Sheet>

{#if asking}
  <dialog use:over={OVER_ALL} use:escapes aria-label={asking.label} oncancel={(e) => { e.preventDefault(); asking = null; }}>
    <h2>{asking.ask.title}</h2>
    <div class="ask">
      <button class="text-button" onclick={() => (asking = null)}>Cancel</button>
      <button class="text-button danger" onclick={() => { const row = asking; asking = null; onclose(); row.run(); }}>{asking.ask.yes}</button>
    </div>
  </dialog>
{/if}

<style>
  .label {
    padding: 0 20px 8px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    color: var(--muted);
    font-size: calc(12rem / 16);
    border-bottom: 1px solid var(--line);
  }

  .named {
    display: flex;
    flex-direction: column;
  }

  .name-line {
    overflow: hidden;
    color: var(--text);
    font-size: calc(14rem / 16);
    font-weight: 600;
    text-overflow: ellipsis;
  }

  .rows {
    display: flex;
    flex-direction: column;
    padding: 4px 0;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 16px;
    min-height: 48px;
    padding: 0 20px;
    border: 0;
    background: none;
    color: var(--icon);
    font-size: calc(14rem / 16);
    text-align: left;
  }

  .row.danger,
  .row.danger .name {
    color: var(--danger);
  }

  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    color: var(--text);
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .lines {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .lines .name {
    flex: none;
  }

  .note {
    display: flex;
    color: var(--muted);
    font-size: calc(12rem / 16);
    white-space: nowrap;
  }

  .note-text {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .where {
    flex: none;
  }

  .row[aria-current='page'] .name {
    font-weight: 600;
  }

  .detail {
    flex: none;
    max-width: 40%;
    overflow: hidden;
    color: var(--muted);
    font-size: calc(12rem / 16);
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .blank {
    width: 20px;
  }

  /* A flush row's detail, as a history row's host, shows whole: the name gives way. */
  .detail.whole {
    max-width: none;
  }

  .tick {
    color: var(--accent);
  }

  .dot {
    width: 10px;
    height: 10px;
    margin: 0 5px;
    border-radius: 50%;
  }

  .naming {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 8px 16px;
  }

  .naming input {
    height: 48px;
    font-size: calc(14rem / 16);
  }

  .answers,
  .ask {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  .ask {
    margin-top: 20px;
  }

  dialog {
    outline: none;
    width: min(320px, calc(100% - 32px));
    padding: 20px;
    border: 1px solid var(--line);
    border-radius: 16px;
    background: var(--surface);
    color: var(--text);
    box-shadow: var(--shadow-float);
  }

  /* A finger's least, 48px each way, as the sheet's rows. */
  .ask button {
    min-width: 48px;
    min-height: 48px;
    padding: 0 16px;
  }

  dialog::backdrop {
    background: color-mix(in srgb, var(--bar) 70%, transparent);
  }

  h2 {
    margin: 0;
    font-size: calc(15rem / 16);
    font-weight: 600;
  }

  .row:active {
    background: var(--accent-tint);
  }

  button:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring-inset);
  }
</style>
