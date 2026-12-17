<script>
  import { onDestroy } from 'svelte';
  import { send, shell, state as go } from '@/sdk/svelte.svelte.js';
  import Icon from './Icon.svelte';
  import { bareURL, nextQuery } from './queries.js';

  // The bar's field on the Tabs page: what is typed (query) filters the cards, and two rows
  // beside the field, towards the cards, go to the address it makes or search the web for it,
  // each in a new tab (onopen). Enter shows the first open tab found (onenter says whether
  // there was one), or else takes the first row; before Go has answered for what is typed now,
  // what was typed. Held at rest it gives the bar's sheet (onhold). typing is whether it has
  // the keyboard, and covered how much of the cards the rows lie over.
  let { query = $bindable(), typing = $bindable(), covered = $bindable(), top, onenter, onopen, onhold } = $props();
  let input;
  let height = $state(0);
  let visit = $state(null);
  let search = $state(null);
  // The last suggest sent and its text, and the text the rows answer.
  let asked = 0;
  let askedFor = '';
  let answers = $state('');
  const words = $derived(query.trim());
  const rows = $derived(words ? [visit, search].filter(Boolean) : []);
  $effect(() => {
    covered = rows.length ? height : 0;
  });
  onDestroy(() => {
    typing = false;
    covered = 0;
  });

  function ask() {
    if (!words) {
      visit = search = null;
      asked = 0;
      return;
    }
    askedFor = query;
    send({ t: 'suggest', id: (asked = nextQuery()), text: query, kinds: ['address', 'search', 'history'], rows: 5 });
  }

  export function suggestions(m) {
    if (m.id !== asked) return;
    const first = m.items[0];
    visit = first && (first.kind === 'address' || first.inline) ? first : null;
    search = m.items.find((row) => row.kind === 'search') || null;
    answers = askedFor;
  }

  function enter() {
    if (!words || onenter()) return;
    const row = answers === query ? rows[0] : null;
    onopen(row, words);
  }

  function clear() {
    query = '';
    ask();
    input.focus();
  }

  // As the address field's: a hold is a contextmenu while the finger is down on a field that
  // wasn't being typed in.
  let atRest = true;
  let pressing = false;
</script>

<div class="tabs-field" class:typing role="search" aria-label="Search tabs or visit a site">
  <span class="glass"><Icon name="search" size={18} /></span>
  <input
    bind:this={input}
    bind:value={query}
    oninput={ask}
    aria-label="Search tabs or visit a site"
    placeholder="Search tabs or visit a site"
    autocomplete="off"
    autocapitalize="off"
    spellcheck="false"
    enterkeyhint="go"
    inputmode="url"
    onfocus={() => (typing = true)}
    onblur={() => (typing = false)}
    onpointerdown={() => {
      atRest = !typing;
      pressing = true;
    }}
    onpointerup={() => (pressing = false)}
    onpointercancel={() => (pressing = false)}
    oncontextmenu={(e) => {
      if (!atRest || !pressing) return;
      e.preventDefault();
      input.blur();
      onhold();
    }}
    onkeydown={(e) => e.key === 'Enter' && enter()}
  />
  {#if query}
    <button class="clear" aria-label="Clear search" onmousedown={(e) => e.preventDefault()} onclick={clear}><Icon name="close" size={18} /></button>
  {/if}
  {#if rows.length}
    <!-- A press here mustn't take the keyboard from the field. -->
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <ul class="rows" class:below={top} class:wide={!typing} aria-label="In a new tab" data-answers={answers} use:shell bind:offsetHeight={height} onmousedown={(e) => e.preventDefault()}>
      {#each rows as row (row.kind === 'search')}
        <li>
          <button class="go" onclick={() => onopen(row)}>
            <Icon name={row.kind === 'search' ? 'search' : 'globe'} />
            <span class="lines">
              <span class="title">{row.kind === 'search' ? row.title : bareURL(row.url)}</span>
              <span class="sub">{row.kind === 'search' ? `${row.detail} in a new tab` : 'Visit in a new tab'}</span>
            </span>
          </button>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .tabs-field {
    position: relative;
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    height: 40px;
    padding: 0 6px 0 14px;
    box-sizing: border-box;
    border-radius: 20px;
    background: var(--surface);
    color: var(--text);
  }

  .typing {
    box-shadow: inset 0 0 0 1.5px var(--accent);
  }

  .glass {
    flex: none;
    display: grid;
    color: var(--muted);
  }

  /* The field and its Clear reach 48px, the bar's height, past the 40px pill. */
  input {
    flex: 1;
    min-width: 0;
    height: 48px;
    margin: -4px 0;
    padding: 0;
    border: 0;
    outline: none;
    background: none;
    color: inherit;
    font-family: inherit;
    font-size: calc(14 * var(--capped-rem) / 16);
    text-overflow: ellipsis;
  }

  input::placeholder {
    color: var(--muted);
  }

  button {
    padding: 0;
    border: 0;
    background: none;
    color: var(--icon);
  }

  .clear {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    margin: -4px -6px -4px 0;
    border-radius: 50%;
  }

  /* The bar's width: the 8px before the pill, and the count and ⋯ after it, 48px each with a
     4px gap before each, and New tab too at rest. */
  .rows {
    position: absolute;
    left: -8px;
    right: -104px;
    bottom: calc(100% + 4px);
    margin: 0;
    padding: 0;
    list-style: none;
    background: var(--surface);
    border-top: 1px solid var(--line);
  }

  .rows.wide {
    right: -156px;
  }

  .rows.below {
    top: calc(100% + 4px);
    bottom: auto;
    border-top: 0;
    border-bottom: 1px solid var(--line);
  }

  li + li {
    border-top: 1px solid var(--line);
  }

  .go {
    display: flex;
    align-items: center;
    gap: 14px;
    width: 100%;
    height: 48px;
    padding: 0 16px;
    text-align: left;
  }

  .go:active {
    background: var(--press);
  }

  .lines {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .title,
  .sub {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .title {
    color: var(--text);
    font-size: calc(14 * var(--capped-rem) / 16);
  }

  .sub {
    color: var(--muted);
    font-size: calc(12 * var(--capped-rem) / 16);
  }

  button:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring-inset);
  }
</style>
