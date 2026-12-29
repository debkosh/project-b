<script>
  import { tick, untrack } from 'svelte';
  import { asksFolders, chooseSuggestion, focusPage, searchBookmarks, send, shell, state as app, typedFirst } from '@/sdk/svelte.svelte.js';
  import { bookmarksUnder, inFolder } from '@/ui/bookmarks.js';
  import { enterRuns } from '@/sdk/suggest.js';
  import ActionRow from '@/ui/ActionRow.svelte';
  import Icon from './Icon.svelte';
  import Mark from './Mark.svelte';
  import { popupsWord, refused, siteMark } from '@/sdk/sites.js';
  import { bareURL, nextQuery } from './queries.js';
  import { addressOf, hostName, shownAddress, shownParts } from '@/names.js';
  import AddressShown from '@/ui/AddressShown.svelte';

  // The address pill. At rest it shows the host and the page's lock; a tap turns it into
  // the field, with the whole address selected (docs/daily-driver.md, What the address field
  // suggests). One layer: while the field is focused either its list covers the page down to
  // the keyboard, or nothing covers it. With nothing typed over a new tab nothing does, as
  // the new tab page is the list; over a page it is the page's own row, with Copy, Share and
  // Edit, and while bookmarksCommandBox is on the bookmarks as one row of tiles. Typing asks
  // Go for its list: Enter's row first, the rest of its address drawn after what is typed, then up to two open tabs,
  // then the pages and bookmarks by their visits, the search last, or second while an
  // address completes, as many rows as fit, five
  // under three letters. The list lies away from the field towards the page, the first row
  // next to it: a tap on a row goes there, its ↖ puts it in the field. Enter opens what the
  // field shows: the address it completes to, else what is typed. Escape or a
  // press in the page puts the address back. A tap on the page's row, or its Edit, puts the
  // whole address back in the field, the caret at its end. Held at rest the field gives its
  // own sheet (onhold), not the system's selection; a held suggestion gives the link sheet
  // (onholdlink), with Remove from history on a page from history.
  let { tab, top, onedit, onsite, onhold = () => {}, onholdlink = () => {} } = $props();
  let input;
  let editing = $state(false);
  // What the field holds, only ever what was typed, and what it held at the last change.
  let text = $state('');
  let typed = '';
  // The rest of the address that what is typed completes to, and its row. It is drawn after
  // the caret and never put in the field (docs/ux-guide.md, "Completing an address"): a
  // phone's keyboard holds what it composes as its own, and deletes a completion it finds in
  // the field by an old count, letters typed since with it, so that Enter opened another page.
  let completion = $state('');
  let completing = null;
  // The addresses a Backspace has declined, until the field is emptied or left.
  const declined = new Set();
  // Whether the caret is at the end with nothing selected, and the room after what is typed.
  let atEnd = $state(false);
  let after = $state(0);
  let layer = $state();
  let layerWidth = $state(0);
  let measured = $state();
  // Too narrow a room shows nothing of the rest, and what doesn't show isn't opened.
  const drawn = $derived(atEnd && after >= 24 ? completion : '');
  // What a screen reader is told, once for each address completed.
  let said = $state('');
  // A delete says the person wants what they typed, so the next answer completes nothing.
  let deleting = false;
  // Go's answer, and the rows listed from it: Enter's first, and the search second while an
  // address completes, a tap away.
  let answer = $state([]);
  const items = $derived.by(() => {
    if (!answer[0]?.inline) return answer;
    if (!drawn) return typedFirst(answer, answers);
    const search = answer.find((r) => r.kind === 'search');
    return search ? [answer[0], search, ...answer.slice(1).filter((r) => r !== search)] : answer;
  });
  // The id of the last suggest sent: only its answer is listed.
  let asked = 0;
  // The text the last suggest was for, and the text the list on screen answers, which the
  // list carries as data-answers: until Go's answer comes, it is an earlier text's.
  let askedFor = '';
  let answers = $state('');
  // Whether nothing is typed: the field as it was tapped, or emptied.
  let blank = $state(true);
  // The room between the field and the keyboard, which the list covers.
  let room = $state(0);

  // While bookmarksCommandBox is on, with nothing typed on a page the bookmarks show as one
  // row of tiles, sideways for more, every bookmark of every folder; folders live on the new
  // tab page and in All bookmarks (docs/bookmark-folders.md, Where bookmarks show).
  const marksOn = $derived(!!app.prefs.bookmarksCommandBox && bookmarksUnder(app.bookmarks, '') > 0);
  const under = (id) => inFolder(app.bookmarks, id).flatMap((e) => (e.kind === 'folder' ? under(e.id) : [e]));
  // Asking a folder at a time, the shell hasn't every bookmark: Go finds them, every one in
  // the same order, a hundred at a time, again when the field opens or the folders change.
  let found = $state([]);
  let more = false;
  let asking = false;
  async function findMore(from) {
    if (asking) return;
    asking = true;
    const got = await searchBookmarks('', '', from);
    asking = false;
    found = from ? [...found, ...got.found] : got.found;
    more = got.more;
  }
  $effect(() => {
    if (asksFolders() && marksOn && editing) {
      app.bookmarkFolders;
      untrack(() => findMore(0));
    }
  });
  const marks = $derived(marksOn ? (asksFolders() ? found : under('')) : []);
  // Thousands of tiles drawn at the tap took the field's opening and the first letter typed
  // tens of milliseconds each on a phone (core/perf's big profile): the row draws 40, and 40
  // more each time its end comes within a row's width as it is scrolled sideways.
  const markStep = 40;
  let marksDrawn = $state(markStep);
  const drawnMarks = $derived(marks.length > marksDrawn ? marks.slice(0, marksDrawn) : marks);
  function nearEnd(el) {
    const seen = new IntersectionObserver(
      () => {
        // Where the end is now: a word from the observer can be from before the row was drawn.
        const row = el.parentElement.getBoundingClientRect();
        if (el.getBoundingClientRect().left > row.right + row.width) return;
        if (marksDrawn >= marks.length) {
          if (more) findMore(found.length);
          return;
        }
        marksDrawn += markStep;
        // Looked at again once drawn: an end still in view says nothing new by itself.
        tick().then(() => {
          seen.unobserve(el);
          seen.observe(el);
        });
      },
      { root: el.parentElement, rootMargin: '0px 100% 0px 0px' },
    );
    seen.observe(el);
    return { destroy: () => seen.disconnect() };
  }
  // A document goes by its file's name: on a phone its address is the store's, content://….
  const address = $derived(tab.document ? '' : tab.url);
  const onPage = $derived(editing && blank && !!address);
  const open = $derived(editing && (onPage || (!blank && items.length > 0)));

  // A site's address at rest shows through AddressShown: the whole address, its host in full
  // ink and the rest muted, or the site's name alone as a setting has it (docs/ux-guide.md,
  // "The address at rest"). A host too long is cut from its start, so its end, which names
  // who owns it, always shows: "…exmple-4nf.blocking.test", never "bank.example.com…" for
  // bank.example.com.evil.test.
  const siteOnly = $derived(!!app.prefs.addressSiteOnly);
  const parts = $derived.by(() => {
    if (editing || !address) return null;
    return shownParts(address, siteOnly);
  });
  const host = $derived.by(() => {
    if (tab.document) return tab.title;
    if (!address) return '';
    try {
      const u = new URL(address);
      return u.protocol === 'http:' || u.protocol === 'https:' ? hostName(address).replace(/^www\./, '') : address;
    } catch {
      return address;
    }
  });
  // What went wrong with the page, said at the pill's end. A page refused for its site
  // failed at nothing: its mark below says why.
  const status = $derived(tab.blocked ? 'Blocked' : tab.crashed ? 'Crashed' : tab.error && !refused(tab) ? 'Failed' : '');
  // The lock only for a page that shows: one that failed, crashed or was blocked has the
  // warning, beside the pill's word for what went wrong.
  const secure = $derived(status ? 'warn' : address.startsWith('https:') ? 'lock' : address.startsWith('http:') ? 'warn' : '');
  // A page that reached the tab over a connection that isn't secure, an http page or a
  // certificate passed with Open anyway, says so in words at the pill's start, as Chrome
  // does; the words are part of the site's mark, which opens the site's sheet. A site the
  // dangerous sites' lists name says Dangerous the same way, refused or opened anyway.
  const marked = $derived(status ? '' : siteMark(tab));
  // Each row's icon says its kind, so a typed list has no headings.
  const kindIcons = { tab: 'tab', history: 'history', bookmark: 'star', search: 'search', address: 'globe', closed: 'closed' };
  // The list from the field outwards: under a field on top, over one at the bottom with
  // the first row nearest it, or, as suggestionsFromTop has it, from the screen's top down.
  const fromTop = $derived(!top && !!app.prefs.suggestionsFromTop);
  const shown = $derived(top || fromTop ? items : [...items].reverse());

  $effect(() => onedit(editing));

  $effect(() => {
    text;
    layerWidth;
    after = completion && layer && measured ? layer.clientWidth - measured.offsetWidth : 0;
  });

  function caret() {
    atEnd = !!input && input.selectionStart === input.selectionEnd && input.selectionEnd === input.value.length;
  }

  function complete(rest, row) {
    completion = rest;
    completing = rest ? row : null;
    const whole = rest ? typed + rest : '';
    if (whole.toLowerCase() !== said.toLowerCase()) said = whole;
  }

  // The room from the field to the keyboard, or to the window's top over a bar at the foot.
  function measure() {
    const r = input?.closest('.address')?.getBoundingClientRect();
    if (!r) return;
    room = Math.max(0, top ? window.innerHeight - r.bottom - 4 : r.top - 4);
  }
  $effect(() => {
    if (!editing) return;
    measure();
    window.addEventListener('resize', measure);
    return () => window.removeEventListener('resize', measure);
  });

  // How many rows Go is asked for: five under three letters; from three as many 48px rows as
  // fit, at least five and at most eight.
  function rowsFor(t) {
    if ([...t.trim()].length < 3) return 5;
    return Math.min(8, Math.max(5, Math.floor(room / 48)));
  }

  function begin() {
    if (editing) return;
    editing = true;
    text = shownAddress(address);
    typed = '';
    forget();
    blank = true;
    // After the value is in, so the whole of it is selected.
    queueMicrotask(() => input.select());
  }

  function end() {
    editing = false;
    asked = 0;
    forget();
  }

  function forget() {
    answer = [];
    complete('', null);
    declined.clear();
  }

  function ask() {
    askedFor = typed;
    const kinds = ['address', 'search', 'tab', 'history', 'action', ...(app.prefs.bookmarksCommandBox ? ['bookmark'] : [])];
    send({ t: 'suggest', id: (asked = nextQuery()), text: typed, kinds, rows: rowsFor(typed) });
  }

  // A letter that is the completion's next one keeps the rest of it on show until Go answers;
  // a Backspace declines the address, so what is typed can be searched for.
  function oninput(e) {
    const was = typed;
    const how = e?.inputType ?? '';
    // A keyboard ending a word can put the same letters in again.
    if (text === was && text) return caret();
    typed = text;
    // A keyboard that composes deletes by putting a shorter word in.
    deleting = how.startsWith('delete') || (how !== 'insertText' && text.length < was.length && was.startsWith(text));
    if (completion) {
      const whole = was + completion;
      if (deleting && atEnd) declined.add(whole.toLowerCase());
      const goesOn = text.length > was.length && text.startsWith(was) && whole.toLowerCase().startsWith(text.toLowerCase());
      complete(goesOn ? whole.slice(text.length) : '', completing);
    }
    caret();
    if (text.trim() === '') {
      if (!text) declined.clear();
      blank = true;
      answer = [];
      asked = 0;
      return;
    }
    blank = false;
    ask();
  }

  // A tap on the rest takes it: it goes into the field, the caret at its end.
  async function take() {
    fill(typed + completion);
    await tick();
    input.setSelectionRange(text.length, text.length);
  }

  // Enter: with nothing typed, the address again; with the rest of an address drawn, that
  // address; otherwise the first row while the list answers what is typed now; else, as
  // before any list comes, what was typed, so a fast typist's Enter never opens a row of the
  // list for an earlier text.
  function enter() {
    if (blank) return go(text);
    if (drawn && completing) return choose(completing);
    const row = answers === typed ? items[0] : undefined;
    // The row of an address that isn't drawn isn't what the field shows.
    if (row && !(answer[0].inline && row.url === answer[0].url)) choose(row);
    else go(typed);
  }

  function go(value) {
    if (value.trim() === '') return;
    send({ t: 'navigate', text: addressOf(value.trim(), address), typed: true });
    leave();
  }

  // A row of the list: Go shows its tab, or loads its address or search in this tab.
  function choose(row) {
    chooseSuggestion(row);
    leave();
  }

  function leave() {
    input.blur();
    focusPage();
  }

  function fill(value) {
    text = value;
    input.focus();
    oninput();
  }

  // The page's row: Copy and Share hand its address on, Edit puts the caret at the end of it.
  function copy() {
    send({ t: 'copyText', text: address });
    leave();
  }

  function share() {
    send({ t: 'shareText', text: address });
    leave();
  }

  async function edit() {
    input.focus();
    text = shownAddress(address);
    typed = '';
    forget();
    blank = true;
    asked = 0;
    await tick();
    input.setSelectionRange(text.length, text.length);
  }

  // Whether the press now on the field began at rest: its hold is the field's sheet, even
  // where the press has focused it meanwhile, as a mouse's right button does.
  // A tap that lands on the text it has just selected brings the system's paste menu, a
  // contextmenu once the finger has lifted: only one while it is still down is a hold.
  let atRest = true;
  let pressing = false;

  function held(item) {
    const rows = item.kind === 'history' ? [{ icon: 'close', label: 'Remove from history', danger: true, run: () => send({ t: 'forgetPage', url: item.url }) }] : [];
    leave();
    onholdlink(item.url, item.title, rows);
  }

  // What the shell asks of the field.
  export function focus() {
    input.focus();
    begin();
  }

  export function blur() {
    input.blur();
  }

  export function suggestions(m) {
    if (m.id !== asked || !editing) return;
    answer = m.items;
    answers = askedFor;
    const rest = answer[0]?.inline ?? '';
    const completes = rest && !deleting && !declined.has((typed + rest).toLowerCase());
    complete(completes ? rest : '', answer[0]);
  }
</script>

<svelte:document onselectionchange={() => editing && caret()} />

<div class="address" class:editing>
  {#if !editing && marked}
    <button type="button" class="mark insecure" aria-label="{marked} · Site settings" onclick={onsite}><Icon name="warn" size={16} /><span aria-hidden="true">{marked}</span></button>
  {:else if !editing && secure}
    <button type="button" class="mark" aria-label="Site settings" onclick={onsite}><Icon name={secure} size={16} /></button>
  {/if}
  <span class="field">
  <input
    bind:this={input}
    class:shown={!!parts}
    value={editing ? text : parts ? (siteOnly ? parts.host : shownAddress(address)) : host}
    oninput={(e) => {
      text = e.currentTarget.value;
      oninput(e);
    }}
    onpointerdown={() => {
      atRest = !editing;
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
    aria-label="Address"
    placeholder="Search or type an address"
    autocomplete="off"
    autocapitalize="off"
    spellcheck="false"
    enterkeyhint="go"
    inputmode="url"
    onfocus={begin}
    onblur={() => {
      end();
      // A press in the page takes the window's keyboard, not the field's: let it go, so
      // the field doesn't take it back when the shell next has the keyboard.
      setTimeout(() => !document.hasFocus() && document.activeElement === input && input.blur());
    }}
    onkeydown={(e) => {
      if (e.key === 'Enter') enter();
      else if (e.key === 'Escape') leave();
    }}
  />
  {#if parts}
    <AddressShown {parts} />
  {/if}
  {#if editing && completion}
    <!-- A screen reader is told below; the field itself holds what was typed. -->
    <span class="completes" aria-hidden="true" bind:this={layer} bind:clientWidth={layerWidth}
      ><span class="typed" bind:this={measured}>{text}</span>{#if drawn}<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions --><span
          class="drawn" onmousedown={(e) => e.preventDefault()} onclick={take}>{drawn}</span
        >{/if}</span
    >
  {/if}
  {#if editing}
    <span class="said" aria-live="polite">{enterRuns(items) ? `Enter: ${items[0].title}` : said && `Completes to ${said}`}</span>
  {/if}
  </span>
  {#if !editing && tab.popupsBlocked}
    <!-- The popups Links to other sites closed on this page: a tap opens the site's sheet. -->
    <button type="button" class="popups" aria-label={popupsWord(tab.popupsBlocked)} onclick={onsite}>
      <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <rect x="2" y="3.5" width="9" height="8" rx="1.5" />
        <path d="M5 1.75h7.75a1.5 1.5 0 0 1 1.5 1.5V9M2.5 13.5l11-11" />
      </svg>
      {tab.popupsBlocked}
    </button>
  {/if}
  {#if !editing && status}
    <span class="status">{status}</span>
  {/if}
  {#if editing && text}
    <!-- A press here mustn't take the keyboard from the field. -->
    <button class="clear" aria-label="Clear" onmousedown={(e) => e.preventDefault()} onclick={() => fill('')}><Icon name="close" size={18} /></button>
  {/if}
  {#if !editing && tab.loading}
    <span class="progress" style:width="{Math.max(tab.progress, 0.05) * 100}%"></span>
  {/if}
  {#if open}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="drop" class:below={top} class:from-top={fromTop && !onPage} style:height="{room}px" use:shell onmousedown={(e) => e.preventDefault()}>
      {#if onPage}
        {#if top}{@render page()}{/if}
        {#if marks.length}{@render bookmarks()}{/if}
        {#if !top}{@render page()}{/if}
      {:else}
        <ul class="suggestions" class:below={top} aria-label="Suggestions" data-answers={answers}>
          {#each shown as item (`${item.kind}:${item.action || item.tab || item.url}`)}
            <li data-kind={item.kind} class:enter={item === items[0] && enterRuns(items)}>
              <button class="go" onclick={() => choose(item)} oncontextmenu={(e) => {
                e.preventDefault();
                if (item.url && item.kind !== 'search') held(item);
              }}>
                {#if item.kind === 'action'}
                  <ActionRow row={item} />
                {:else}
                <Icon name={kindIcons[item.kind] || 'globe'} />
                <span class="lines">
                  <span class="title">{item.title || item.url}</span>
                  <span class="url">{item.kind === 'search' || item.kind === 'address' ? item.detail : bareURL(item.url)}</span>
                </span>
                {#if item.kind === 'tab'}<span class="switch-tab">Switch to tab</span>{/if}
                {/if}
              </button>
              {#if item.kind !== 'tab' && item.kind !== 'action'}
                <button class="fill" aria-label="Edit {item.kind === 'search' ? item.title : item.url}" onclick={() => fill(item.kind === 'search' ? item.title : item.url)}><Icon name={top ? 'fill' : 'fillDown'} /></button>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  {/if}
</div>

{#snippet page()}
  <div class="this-page" role="group" aria-label="This page">
    <button class="whole" onclick={edit}>
      <Mark url={address} title={tab.title} size={32} />
      <span class="lines">
        <span class="title">{tab.title || host}</span>
        <span class="url">{bareURL(address)}</span>
      </span>
    </button>
    <button class="fill" aria-label="Copy address" onclick={copy}><Icon name="copy" /></button>
    <button class="fill" aria-label="Share" onclick={share}><Icon name="share" /></button>
    <button class="fill" aria-label="Edit address" onclick={edit}><Icon name="edit" /></button>
  </div>
{/snippet}

{#snippet bookmarks()}
  <div class="marks" role="region" aria-label="Bookmarks">
    <p class="label" aria-hidden="true">Bookmarks</p>
    <ul class="tiles" aria-label="Bookmarks">
      {#each drawnMarks as b (b.id)}
        <li><button class="tile" onclick={() => go(b.url)}><Mark url={b.url} title={b.title} size={48} /><span class="name">{b.title || b.url}</span></button></li>
      {/each}
      {#if drawnMarks.length < marks.length || (asksFolders() && more)}<li class="more" aria-hidden="true" use:nearEnd></li>{/if}
    </ul>
  </div>
{/snippet}

<style>
  .address {
    position: relative;
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    height: 40px;
    padding: 0 6px 0 14px;
    gap: 6px;
    box-sizing: border-box;
    border-radius: 20px;
    background: var(--surface);
    color: var(--text);
  }

  .address.editing {
    box-shadow: inset 0 0 0 1.5px var(--accent);
  }

  /* The site's mark opens its sheet: a 48px target, past the pill's own height. */
  .mark {
    display: grid;
    place-items: center;
    flex: none;
    width: 48px;
    height: 48px;
    margin: -4px -12px -4px -16px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--icon);
  }

  /* Not secure: the warning and the words in --danger, a hairline parting them from the
     host. The button grows to hold the words, keeping its 48px height. */
  .mark.insecure {
    display: flex;
    gap: 4px;
    width: auto;
    margin-right: 0;
    padding: 0 8px 0 16px;
    color: var(--danger);
    font: inherit;
    font-size: calc(12 * var(--capped-rem) / 16);
    font-weight: 500;
    white-space: nowrap;
  }

  .mark.insecure span {
    padding-right: 8px;
    border-right: 1px solid var(--line);
    line-height: calc(16 * var(--capped-rem) / 16);
  }

  /* The field and its Clear reach 48px, the toolbar's height, past the 40px pill. */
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
    font-size: inherit;
    font-weight: inherit;
    text-overflow: ellipsis;
  }

  /* The address in the field's own weight, ux's: an address isn't a heading. */
  .field {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    position: relative;
    font-size: calc(14 * var(--capped-rem) / 16);
    font-weight: 400;
  }

  /* A site's address at rest shows through AddressShown, over the field, whose own text is
     hidden. */
  input.shown {
    color: transparent;
  }

  input.shown::selection {
    background: none;
    color: transparent;
  }


  .editing input {
    font-weight: 400;
  }

  /* The rest of the address that what is typed completes to, over the field: as wide a room
     as the typed letters take, hidden, then the rest as if selected, cut at the field's edge.
     The line is the field's own height, or the two parts' letters stand a pixel apart. */
  .completes {
    line-height: normal;
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    overflow: hidden;
    white-space: pre;
    pointer-events: none;
  }

  .typed {
    flex: none;
    visibility: hidden;
  }

  .drawn {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    background: var(--accent-soft);
    color: var(--text);
    pointer-events: auto;
  }

  .said {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }

  input::placeholder {
    color: var(--muted);
    font-weight: 400;
  }

  /* A 48px target past the pill's height, as the site's mark is. */
  .popups {
    flex: none;
    display: flex;
    align-items: center;
    gap: 3px;
    min-width: 48px;
    height: 48px;
    margin: -4px 0;
    padding: 0 8px;
    border: 0;
    background: none;
    color: var(--icon);
    font: inherit;
    font-size: calc(13 * var(--capped-rem) / 16);
    font-weight: 600;
  }

  /* Failed, Crashed or Blocked is a page's state, not a danger: muted, as a tag is. */
  .status {
    flex: none;
    padding: 2px 8px;
    border: 1px solid var(--line);
    border-radius: 10px;
    color: var(--muted);
    font-size: calc(12 * var(--capped-rem) / 16);
  }

  .clear {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    margin: -4px -6px -4px 0;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--icon);
  }

  .progress {
    position: absolute;
    left: 14px;
    bottom: 0;
    max-width: calc(100% - 28px);
    height: 2px;
    border-radius: 1px;
    background: var(--accent);
    transition: width var(--motion) var(--ease);
  }

  /* What lies away from the field towards the page, covering it down to the keyboard: the
     suggestions, or the page's row and the bookmarks. Over a bar at the foot its rows sit
     nearest the field. */
  .drop {
    position: absolute;
    /* The toolbar's width: the 8px before the pill, and the count and ⋯ after it, 48px each
       with a 4px gap before each. */
    left: -8px;
    right: -104px;
    bottom: calc(100% + 4px);
    z-index: 5;
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
    box-sizing: border-box;
    background: var(--surface);
    border-top: 1px solid var(--line);
  }

  .drop.below {
    top: calc(100% + 4px);
    bottom: auto;
    justify-content: flex-start;
    border-top: 0;
  }

  .drop.from-top {
    justify-content: flex-start;
  }

  .suggestions {
    flex: 0 1 auto;
    min-height: 0;
    margin: 0;
    padding: 0;
    list-style: none;
    overflow-y: auto;
    overscroll-behavior: contain;
  }

  /* The bookmarks: one row of tiles, scrolling sideways. */
  .marks {
    flex: none;
    padding: 4px 0 8px;
  }

  .label {
    display: flex;
    align-items: center;
    height: 28px;
    margin: 0;
    padding: 0 16px;
    color: var(--muted);
    font-size: calc(13 * var(--capped-rem) / 16);
    font-weight: 500;
  }

  .tiles {
    display: flex;
    margin: 0;
    padding: 0 8px;
    overflow-x: auto;
    scrollbar-width: none;
    list-style: none;
  }

  .marks .tiles li {
    flex: none;
    height: auto;
    border: 0;
  }

  .marks .tiles li.more {
    width: 1px;
  }

  .tile {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    width: 76px;
    padding: 4px 0 0;
    border: 0;
    background: none;
    color: var(--text);
    font-size: calc(12 * var(--capped-rem) / 16);
  }

  .tile .name {
    max-width: 72px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  li {
    display: flex;
    align-items: center;
    height: 48px;
    border-bottom: 1px solid var(--line);
  }

  .below li {
    border-bottom: 0;
    border-top: 1px solid var(--line);
  }

  li:last-child {
    border-bottom: 0;
  }

  .go {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 14px;
    height: 100%;
    padding: 0 0 0 16px;
    border: 0;
    background: none;
    color: var(--icon);
    text-align: left;
  }

  .lines {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .title,
  .url {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .title {
    color: var(--text);
    font-size: calc(14 * var(--capped-rem) / 16);
  }

  .url {
    color: var(--muted);
    font-size: calc(12 * var(--capped-rem) / 16);
  }

  .go :global(.ui-action) {
    gap: 14px;
    padding-right: 16px;
    color: var(--text);
    font-size: calc(14 * var(--capped-rem) / 16);
  }

  .go :global(.ui-action svg) {
    width: 20px;
    height: 20px;
  }

  /* Enter runs this action, rather than searching. */
  li.enter {
    background: var(--accent-tint);
  }

  .go :global(.ui-action-words) {
    flex-direction: column;
    gap: 2px;
  }

  .go :global(.ui-action-note) {
    font-size: calc(12 * var(--capped-rem) / 16);
  }

  .go :global(.ui-action-key) {
    display: none;
  }

  .fill {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--icon);
  }

  button:focus-visible {
    box-shadow: var(--focus-ring-inset);
  }

  /* The page's own row, with nothing typed: its mark, title and address, then Copy, Share
     and Edit, on the bar's colour, as the field it belongs to. */
  .this-page {
    flex: none;
    display: flex;
    align-items: center;
    gap: 14px;
    min-height: 56px;
    padding: 0 0 0 16px;
    background: var(--bar);
    color: var(--icon);
  }

  .this-page .lines {
    margin-right: 4px;
  }

  /* The row's icon and words, one button: a tap puts the address back in the field. */
  .whole {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 14px;
    min-height: 56px;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
  }

  .this-page + .marks,
  .marks + .this-page {
    border-top: 1px solid var(--line);
  }

  /* An open tab's row says what a tap does, as Chrome's does, where ↖ would be. */
  .switch-tab {
    flex: none;
    margin-right: 12px;
    padding: 3px 8px;
    border: 1px solid var(--line);
    border-radius: 10px;
    color: var(--accent);
    font-size: calc(12 * var(--capped-rem) / 16);
    font-weight: 500;
    white-space: nowrap;
  }
</style>
