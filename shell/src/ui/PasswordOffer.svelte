<script>
  import { tick, untrack } from 'svelte';
  import { hostName } from '@/names.js';
  import { shell, state as go } from '@/sdk/svelte.svelte.js';
  import { dismissOffer, escapeOffer, generatedFor, generatePasswords, managePasswords, offerPicks, offerShowing, overOffer, placeOffer, shortHost } from '@/sdk/passwords.js';
  import { pushEscape } from '@/ui/escape.js';
  // The list's styles, .password-offer and its rows, and the design system's menu's.
  import '@/ui/PasswordOffer.vue';

  // The saved logins Go offers at a field of the page the person pressed
  // (docs/password-autofill.md), as PasswordOffer.vue is for the Vue shells: the design
  // system's floating menu under the field, outside the page, so no script of the page's
  // can reach it or steer a press on it. A press on a login fills it. The page keeps the
  // keyboard; Go moves the current row (offer.at) with the field's arrow keys. A shell
  // gives it its own look with its tokens, and flat draws it square and shadowless.
  let { flat = false } = $props();

  const offer = $derived(offerShowing(go));
  const generated = $derived(generatedFor(go, offer));
  const pageHost = $derived.by(() => {
    const tab = offer && go.tabs.find((t) => t.id === Number(offer.tab));
    try {
      return hostName(tab.url);
    } catch {
      return '';
    }
  });

  let el = $state();
  let pos = $state({ left: 0, top: 0, width: 0 });
  const picks = offerPicks();

  async function place() {
    const at = placeOffer(offer);
    if (!at) return;
    pos = at;
    await tick();
    const h = el?.getBoundingClientRect().height;
    if (h) pos = placeOffer(offer, h) || pos;
  }

  // Each new offer, and only a new one: Go sends the offer again as its current row moves.
  // Its half second, Escape, and its place.
  const offerId = $derived(offer?.id);
  $effect(() => {
    if (!offerId) return;
    return untrack(() => {
      picks.shown();
      place();
      return pushEscape(() => escapeOffer(offer));
    });
  });
  // Each new set of generated passwords has its own half second, and the list its new size.
  $effect(() => {
    const g = generated;
    untrack(() => {
      if (g) picks.shown();
      if (offer) place();
    });
  });

  // With the keyboard in the list, Up and Down go round its rows.
  function onkeydown(e) {
    const items = [...el.querySelectorAll('[role="menuitem"]')];
    const i = items.indexOf(document.activeElement);
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      items[(i + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length]?.focus();
    }
  }

  // A press on the shell outside it takes it away. A press on the page is the page's, and
  // its form script tells Go, which takes it away.
  function outside(e) {
    if (offer && el && !el.contains(e.target)) dismissOffer(offer);
  }
</script>

<svelte:window onpointerdowncapture={outside} onresize={place} />
{#if offer}
  <div
    bind:this={el}
    use:shell
    class="ui-menu float password-offer"
    class:flat
    role="menu"
    tabindex="-1"
    aria-label="Saved passwords for {offer.site}"
    style:left="{pos.left}px"
    style:top="{pos.top}px"
    style:width="{pos.width}px"
    {onkeydown}
    oncontextmenu={(e) => e.preventDefault()}
  >
    {#if offer.framed}
      <div class="whose">This sign-in is from <b>{offer.site}</b>{#if pageHost}, shown inside {pageHost}{/if}.</div>
    {/if}
    <!-- A page that isn't https: what is filled there can be read on its way. -->
    {#if offer.insecure}<div class="whose">This page isn't secure: what you fill could be read on the way.</div>{/if}
    {#each offer.logins as l, i (l.id)}
      <button type="button" role="menuitem" class="ui-menu-item login" class:at={offer.at === i} aria-current={offer.at === i || undefined} onpointermove={() => overOffer(offer, i)} onclick={() => picks.pick(offer, l)}>
        <!-- The key: 16px at a 1.5px stroke, as the design system's line icons are. -->
        <svg class="key" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <circle cx="5.25" cy="10.75" r="3.25" />
          <path d="M7.6 8.4 13.75 2.25M11 5l1.75 1.75M13 3l1.5 1.5" />
        </svg>
        <span class="name" class:none={!l.username}>{l.username || 'No username'}</span>
        <span class="dots" aria-hidden="true">••••••••</span>
        {#if l.savedFor}<span class="secondary for" title={l.savedFor}>saved for {shortHost(l.savedFor)}</span>{/if}
      </button>
    {/each}
    <!-- Generate password, under any logins: the key with a small +, a new key. -->
    {#if offer.generate && !generated}
      <button type="button" role="menuitem" class="ui-menu-item login" class:at={offer.at === offer.logins.length} aria-current={offer.at === offer.logins.length || undefined} onpointermove={() => overOffer(offer, offer.logins.length)} onclick={() => generatePasswords(offer)}>
        <svg class="key" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <circle cx="5.25" cy="10.75" r="3.25" />
          <path d="M7.6 8.4 11 5M9.25 6.75l1.25 1.25M12.75 1.25v4M10.75 3.25h4" />
        </svg>
        <span class="name">Generate password</span>
      </button>
    {/if}
    {#if generated}
      <div class="generate-head">
        <span class="generate-title">Generate</span>
        <button type="button" class="icon-button step" aria-label="Shorter" title="Shorter" disabled={generated.length <= generated.min} onclick={() => generatePasswords(offer, generated.length - 1)}>−</button>
        <span class="generate-length" role="status" aria-label="Length, {generated.length} characters">{generated.length}</span>
        <button type="button" class="icon-button step" aria-label="Longer" title="Longer" disabled={generated.length >= generated.max} onclick={() => generatePasswords(offer, generated.length + 1)}>+</button>
        <button type="button" class="icon-button step" aria-label="New passwords" title="New passwords" onclick={() => generatePasswords(offer, generated.length)}>
          <!-- LineIcon's retry, as the Vue list has it. -->
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M19 12a7 7 0 1 1-2.05-4.95M19 4.5V8h-3.5" /></svg>
        </button>
      </div>
      {#each generated.kinds as k, i (k.kind)}
        <button type="button" role="menuitem" class="ui-menu-item made" class:at={offer.at === i} aria-current={offer.at === i || undefined} onpointermove={() => overOffer(offer, i)} onclick={() => picks.pickKind(offer, k)}>
          <span class="made-password">{k.password}</span>
          <span class="made-tag">{k.tag}</span>
        </button>
      {/each}
    {:else}
      <div class="ui-menu-separator" role="separator"></div>
      <button type="button" role="menuitem" class="ui-menu-item" onclick={() => managePasswords(offer)}>Manage passwords…</button>
    {/if}
  </div>
{/if}

<style>
  /* Square and shadowless, for a shell that draws so. */
  .flat,
  .flat :global(.ui-menu-item) {
    border-radius: 0;
  }

  .flat {
    box-shadow: none;
  }
</style>
