<script>
  import MenuBar from '@/ui/MenuBar.svelte';
  import PasswordOffer from '@/ui/PasswordOffer.svelte';
  import NewTabSections from '@/ui/NewTabSections.svelte';
  import { background } from '@/ui/background.js';
  import { newTabSuggestions } from '@/ui/newTab.js';
  import { untrack } from 'svelte';
  import { activeTab, connect, focusPage, isNewTab, page, send, setFrame, shell, state as go } from '@/sdk/svelte.svelte.js';
  import Address from './Address.svelte';
  import CrashBar from './CrashBar.svelte';
  import FindBar from './FindBar.svelte';
  import Notice from './Notice.svelte';
  import InstallApp from '@/ui/InstallApp.svelte';
  import Leaving from '@/ui/Leaving.svelte';
  import PageDialog from './PageDialog.svelte';
  import PageMenu from './PageMenu.svelte';
  import PageTitle from './PageTitle.svelte';
  import Prompt from './Prompt.svelte';
  import SideList from './SideList.svelte';
  import TabBar from './TabBar.svelte';
  import Toolbar from './Toolbar.svelte';

  // The minimal shell: a tab bar, a toolbar under it, and the page, square and flat. With
  // the tabs down the side the tab bar goes, the toolbar is the top row, and the tabs are a
  // list on the left. The bars and the page reach the window's edges: it asks for no band.
  setFrame(0);

  const horizontal = $derived(go.tabLayout === 'horizontal');
  // A page in full screen has the whole window: the bars and the side list are hidden
  // rather than taken away, so each keeps what it holds.
  const pageFull = $derived(go.pageFullScreen !== 0 && go.pageFullScreen === go.active);
  let address = $state();
  let find = $state();

  // A tab that becomes active with nothing in it wants the address; one with a page has
  // the keyboard from Go, as it changes (docs/windows.md#focus-is-gos-decided-2026-12-04).
  // What was typed in the field was for the tab before. The shell has to hold the keyboard
  // before its field can. A window left with no tabs wants the address too. It runs once the
  // view has drawn the change, and the view is made once Go's data is in, so the state it is
  // made in counts too: made afresh, as when the shell reloads, it asks for the page itself.
  // One of our tabs has no field: its title is there.
  let made = true;
  function activated() {
    address?.blur();
    if (activeTab(go).url === '') {
      send({ t: 'focusShell' });
      address.focus();
    } else if (made) {
      focusPage();
    }
    made = false;
  }

  $effect(() => {
    go.active;
    if (go.loaded) untrack(activated);
  });

  // New tabs open where New Tab is: over the list on the side, after the tabs on top.
  $effect(() => {
    if (go.loaded) send({ t: 'newTabsAt', text: horizontal ? 'end' : 'start' });
  });

  connect({
    focusAddressBar: () => address?.focus(),
    focusFind: () => find.focus(),
    suggestions: (m) => {
      address?.suggestions(m);
      newTabSuggestions(m);
    },
  });
</script>

<!-- Until Go's snapshot is in, the shell knows nothing of the window: its splash is the
     window's own colour, which the engine paints under the shell, and the app's name. When
     the data comes the UI is made, and the two cross-fade. -->
<div class="splash" aria-busy={!go.loaded}>Project B</div>
{#if go.loaded}
  <div class="window" class:full={pageFull}>
    <MenuBar hidden={pageFull} />
    {#if horizontal}
      <TabBar />
    {/if}
    <Toolbar vertical={!horizontal}>
      {#if activeTab(go).page}
        <PageTitle />
      {:else}
        <Address bind:this={address} url={activeTab(go).url} tab={activeTab(go)} />
      {/if}
    </Toolbar>
    <CrashBar />
    <Prompt />
    <div class="body">
      {#if !horizontal}
        <SideList />
      {/if}
      <main use:page={go.active}>
        {#if isNewTab(activeTab(go))}
          <!-- A new tab loads nothing, so no page shows here: the new tab's sections, on the
               surface (docs/design-system.md, "No shell opens a new tab on a blank page"). -->
          {#key go.active}<div class="blank" use:shell use:background><NewTabSections /></div>{/key}
        {/if}
        {#if activeTab(go).notice}
          <Notice tab={activeTab(go)} />
        {/if}
        <FindBar bind:this={find} />
        <PageDialog />
        <InstallApp tab={go.active} />
        <Leaving />
      </main>
    </div>
    <PageMenu />
    <!-- The saved logins Go offers at a page's field, under it, square and flat. -->
    <PasswordOffer flat />
  </div>
{/if}

<style>
  /* The question over the pages is square and flat, as everything here is. */
  main {
    --leaving-radius: 0;
    --leaving-shadow: none;
  }

  .window {
    position: relative;
    display: flex;
    flex-direction: column;
    height: 100%;
    font: 13px/1 var(--sans);
    color: var(--text);
    transition: opacity var(--motion) var(--ease);
  }

  /* The UI fades in as it is made, as the splash fades out. */
  @starting-style {
    .window {
      opacity: 0;
    }
  }

  /* The splash is only a picture, so a press goes through it to the UI while it fades; then
     it goes. In the shell's own type. */
  .splash {
    position: fixed;
    inset: 0;
    display: grid;
    place-items: center;
    font: 500 15px/1 var(--sans);
    letter-spacing: 0.02em;
    color: rgb(255 255 255 / 0.85);
    user-select: none;
    pointer-events: none;
    transition: opacity var(--motion) var(--ease), display var(--motion) allow-discrete;
  }

  .splash[aria-busy='false'] {
    display: none;
    opacity: 0;
  }

  .full :global(:is(.tabbar, .toolbar, .crash, .prompt, .side)) {
    display: none;
  }

  .body {
    display: flex;
    flex: 1;
    min-height: 0;
  }

  /* The page's area is a layer of its own: what lies over the page (a notice, the find bar, a
     page's dialog) stays under the shell's bars and the menus and panels they open
     (design-system.md, Layers). */
  main {
    position: relative;
    isolation: isolate;
    flex: 1;
    min-width: 0;
  }

  .blank {
    position: absolute;
    inset: 0;
    display: flex;
    justify-content: center;
    align-items: flex-start;
    padding-top: max(48px, 16vh);
    box-sizing: border-box;
    overflow-y: auto;
    background: var(--surface);
  }

</style>
