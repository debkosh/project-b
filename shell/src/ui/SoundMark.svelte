<script>
  import { foldedSound, soundOf, toggleMute } from '@/sdk/sound.js';
  import { tabLabel } from '@/sdk/svelte.svelte.js';
  import { soundPaths } from './soundPaths.js';

  // A tab's sound mark: a speaker while its page plays, struck through while the tab is
  // muted. A press mutes the tab, or unmutes it, and leaves the active tab as it is. label is
  // what its row calls the tab, where that isn't its title. With hidden, not tab, it is a
  // closed folder's, for the tabs it hides (foldedSound).
  let { tab, hidden, small = false, label = tab && tabLabel(tab) } = $props();
  const mark = $derived(hidden ? foldedSound(hidden) : { kind: soundOf(tab), what: label, press: () => toggleMute(tab) });
  const kind = $derived(mark.kind);
  const verb = $derived(kind === 'muted' ? 'Unmute' : 'Mute');
  const size = $derived(small ? 12 : 16);
  const stop = (e) => e.stopPropagation();
</script>

{#if kind}
  <button
    class="sound-mark"
    class:small
    type="button"
    data-sound
    aria-label="{verb} {mark.what}"
    title="{verb} {hidden ? mark.what : 'Tab'}"
    onpointerdown={stop}
    onclick={(e) => (stop(e), mark.press())}
    onkeydown={(e) => e.key === 'Enter' && stop(e)}
  >
    <svg width={size} height={size} viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width={small ? 1.6 : 1.5} stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={soundPaths[kind]} /></svg>
  </button>
{/if}

<style>
  /* 24px round a 16px drawing; small is Minimal's and Terminal's, 20px round 12. */
  .sound-mark {
    display: grid;
    place-items: center;
    flex: none;
    width: 24px;
    height: 24px;
    padding: 0;
    border: 0;
    border-radius: 5px;
    background: none;
    color: inherit;
    cursor: pointer;
    opacity: 0.85;
  }

  .sound-mark.small {
    width: 20px;
    height: 20px;
    border-radius: 0;
  }

  .sound-mark:hover {
    background: color-mix(in srgb, currentColor 14%, transparent);
    opacity: 1;
  }

  .sound-mark:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }
</style>
