<script setup>
import { computed, inject } from 'vue';
import { languageChoices, languageName } from '@/ui/languages.js';
import Row from './Row.vue';
import { send, setPref, state } from './state.js';

// Languages (docs/translate.md, ux's mock): pages are translated on this device. Offer to
// translate pages; the languages the person reads, never offered, the system's always among
// them; the language pages are translated into, the system's unless chosen; the languages
// always translated and those never offered, with the sites never offered under them; and
// the languages downloaded, with their sizes, each with Remove. The prefs are Go's:
// translateOffer and translateInto by name, the three lists together with translateLanguages.
// Go sends the languages there are and those downloaded as translate.

const titled = inject('settingsTitled', false);

const tr = computed(() => state.translate || { languages: [], downloaded: [], system: '' });
const read = computed(() => state.prefs.translateRead || []);
const always = computed(() => state.prefs.translateAlways || []);
const never = computed(() => state.prefs.translateNever || []);

// The three lists go to Go together, each as it is to be.
function lists(change) {
  const next = { read: read.value, always: always.value, never: never.value, ...change };
  send({ t: 'translateLanguages', read: next.read, always: next.always, never: next.never });
}
const without = (list, lang) => list.filter((l) => l !== lang);

// The system's language is always read: its chip has no ×.
const readChips = computed(() => [tr.value.system, ...read.value.filter((l) => l !== tr.value.system)].filter((l) => l));
const addable = computed(() => languageChoices(tr.value.languages).filter((c) => !readChips.value.includes(c.value)));
function addRead(lang) {
  if (lang) lists({ read: [...read.value, lang] });
}

const into = computed(() => state.prefs.translateInto || '');
const intoChoices = computed(() => languageChoices(tr.value.languages, into.value));

// The sites never offered: Translate is Never in their site settings.
const neverSites = computed(() => (state.siteSettings || []).filter((s) => s.settings.some((x) => x.kind === 'translate' && x.value === 'never')).map((s) => s.origin));
const host = (origin) => origin.replace(/^https?:\/\//, '');

const sizeWords = (n) => `${Math.max(1, Math.round(n / 1e6))} MB`;
</script>

<template>
  <section aria-label="Languages" class="languages">
    <h2 v-if="!titled">Languages</h2>
    <p class="secondary lead">Pages are translated on this device: their words never leave it.</p>
    <div class="card">
      <Row v-slot="{ named }" tag="label" label="Offer to translate pages" hint="For a page in a language you don't read">
        <input
          v-bind="named"
          type="checkbox"
          role="switch"
          class="switch"
          :checked="!!state.prefs.translateOffer"
          :aria-checked="String(!!state.prefs.translateOffer)"
          @change="setPref('translateOffer', $event.target.checked)"
        />
      </Row>
      <Row label="Languages you read" hint="Never offered" words="Read">
        <span class="chips" role="list" aria-label="Languages you read">
          <span v-for="l in readChips" :key="l" class="chip" role="listitem" :data-lang="l">
            {{ languageName(l) }}
            <button
              v-if="l !== tr.system"
              type="button"
              class="chip-x"
              :aria-label="`Remove ${languageName(l)} from languages you read`"
              @click="lists({ read: without(read, l) })"
            >
              <svg width="10" height="10" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><path d="M2 2l6 6M8 2 2 8" /></svg>
            </button>
          </span>
          <select v-if="addable.length" class="add" aria-label="Add a language you read" @change="addRead($event.target.value); $event.target.value = ''">
            <option value="" disabled selected>Add…</option>
            <option v-for="c in addable" :key="c.value" :value="c.value">{{ c.label }}</option>
          </select>
        </span>
      </Row>
      <Row label="Translate into" for="translate-into">
        <select id="translate-into" :value="into" @change="setPref('translateInto', $event.target.value)">
          <option value="">{{ tr.system ? `System's language (${languageName(tr.system)})` : "System's language" }}</option>
          <option v-for="c in intoChoices" :key="c.value" :value="c.value">{{ c.label }}</option>
        </select>
      </Row>
    </div>

    <template v-if="always.length">
      <h2 class="group">Always translate</h2>
      <div class="card" aria-label="Always translate">
        <Row v-for="l in always" :key="l" :label="languageName(l)" :data-lang="l">
          <button type="button" class="text-button quiet" :aria-label="`Remove ${languageName(l)} from always translate`" @click="lists({ always: without(always, l) })">Remove</button>
        </Row>
      </div>
    </template>

    <template v-if="never.length || neverSites.length">
      <h2 class="group">Never translate</h2>
      <div class="card" aria-label="Never translate">
        <Row v-for="l in never" :key="l" :label="languageName(l)" :data-lang="l">
          <button type="button" class="text-button quiet" :aria-label="`Remove ${languageName(l)} from never translate`" @click="lists({ never: without(never, l) })">Remove</button>
        </Row>
        <Row v-for="o in neverSites" :key="o" :label="host(o)" hint="Site" :data-site="o">
          <button type="button" class="text-button quiet" :aria-label="`Remove ${host(o)} from never translate`" @click="send({ t: 'forgetSiteSetting', origin: o, kind: 'translate' })">Remove</button>
        </Row>
      </div>
    </template>

    <template v-if="tr.downloaded?.length">
      <h2 class="group">Downloaded languages</h2>
      <div class="card" aria-label="Downloaded languages">
        <Row v-for="d in tr.downloaded" :key="d.lang" :label="languageName(d.lang)" :hint="sizeWords(d.size)" :data-lang="d.lang">
          <button type="button" class="text-button quiet" :aria-label="`Remove ${languageName(d.lang)}`" @click="send({ t: 'translateRemove', lang: d.lang })">Remove</button>
        </Row>
      </div>
    </template>
  </section>
</template>

<style scoped>
.lead {
  margin: 2px 4px 0;
  font-size: calc(13rem / 16);
}

.group {
  margin-top: 16px;
}

.chips {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  align-items: center;
  gap: 4px 6px;
}

.chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 26px;
  padding: 0 10px;
  box-sizing: border-box;
  border: 1px solid var(--line);
  border-radius: 13px;
  font-size: calc(13rem / 16);
}

/* A chip that can go makes room for its ×. */
.chip:has(.chip-x) {
  padding-right: 4px;
}

.chip-x {
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  padding: 0;
  border: 0;
  border-radius: 10px;
  background: none;
  color: var(--muted);
  cursor: pointer;
}

.chip-x:hover {
  background: var(--press);
  color: var(--text);
}

.chip-x:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}

/* Add… reads as the accent's text button, a chooser under it: no arrow, as it opens the
   chooser itself. */
.add {
  field-sizing: content;
  padding-right: 10px;
  border-color: transparent;
  background-color: transparent;
  background-image: none;
  color: var(--accent);
  font-weight: 500;
}
</style>
