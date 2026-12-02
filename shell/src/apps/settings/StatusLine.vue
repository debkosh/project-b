<script setup>
import { setDefaultBrowserHint } from '@/desktop.js';
import { send, setPref, state } from './state.js';

// The nudge at the top of Settings, in both layouts (docs/settings.md, docs/design-system.md):
// one quiet card that says the app isn't the default browser, with Make default and a ×.
// Go owns whether it is; the page shows it. Put away, it stays away: the × sets the pref
// defaultNudgeAway, which Go clears once the app has been the default. While the app is the
// default there is nothing to say. On Linux no app can make itself the default, so the card
// says where in the desktop's settings it's set, with no button.
</script>

<template>
  <section v-if="!state.isDefault && !state.prefs.defaultNudgeAway" class="nudge" aria-label="Status">
    <p class="words">
      Project B isn't your default browser
      <span v-if="state.desktop" class="hint">{{ setDefaultBrowserHint(state.desktop) }}</span>
    </p>
    <button v-if="!state.desktop" type="button" class="text-button primary" @click="send({ t: 'makeDefault' })">Make default</button>
    <button type="button" class="icon-button away" aria-label="Dismiss" @click="setPref('defaultNudgeAway', true)">
      <svg width="9" height="9" viewBox="0 0 9 9" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><path d="M7.43.9.75 7.58M.9.75l6.68 6.68" /></svg>
    </button>
  </section>
</template>

<style scoped>
.nudge {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 16px;
  padding: 8px 8px 8px 16px;
  border-radius: 8px;
  background: var(--accent-tint);
  color: var(--text);
  font-size: calc(13rem / 16);
}

.words {
  flex: 1;
  min-width: 0;
  margin: 0;
}

.hint {
  display: block;
  margin-top: 2px;
  color: var(--muted);
}

.away {
  flex: none;
}
</style>
