<script setup>
import { computed, ref, watch } from 'vue';
import { phone } from '@/phone.js';
import Segmented from '@/ui/Segmented.vue';
import Swatches from '@/ui/Swatches.vue';
import { framePresets } from '@/ui/colours.js';
import Row from './Row.vue';
import { send, setPref, state } from './state.js';
import { dnsHints, dnsModes, dnsStatus, dnsWords, notDoh, validDoh } from './dns.js';

// The settings that are one row each, by part: what Go owns, shown, and the user's changes
// sent back. A row changes only when Go says so.
defineProps({ part: String });

// Where updates come from (docs/release-channels.md): Stable, each release after its full
// run, or Dev, each finished change as it lands.
const channels = [
  { value: 'stable', label: 'Stable' },
  { value: 'dev', label: 'Dev' },
];

const themes = [
  { value: 'system', label: 'System' },
  { value: 'light', label: 'Light' },
  { value: 'dark', label: 'Dark' },
];

// On Android, whether the window's size chooses the shell, or one stays at every size: the
// phone-sized window's or the wide one's, by its name.
const oneShells = computed(() => {
  const a = state.androidShells;
  const name = (list, id) => list.find((s) => s.id === id)?.name || id;
  return [
    { value: '', label: 'By size' },
    { value: 'phone', label: name(a.phones, a.phone) },
    { value: 'wide', label: name(a.wides, a.wide) },
  ];
});

// A phone's address bar: at the foot, by the thumb, or on top.
const positions = [
  { value: 'top', label: 'Top' },
  { value: 'bottom', label: 'Bottom' },
];

// How much fits on a screen: a phone's new tab, bookmark pages and tab switcher
// (docs/design-system.md, On a phone), and a desktop's new tab.
const densities = [
  { value: 'compact', label: 'Compact' },
  { value: 'tiles', label: 'Tiles' },
  { value: 'list', label: 'List' },
];

// What a start opens: the windows and tabs as they were, or a window opened fresh, as the
// shell opens one: Standard on its command box, another shell on a new tab.
const starts = [
  { value: 'continue', label: 'Where you left off' },
  { value: 'fresh', label: 'Start fresh' },
];

// Save to: the folder downloads go to, the pref's or the Downloads folder Go named, by its
// own name, the whole path under it with the home folder as ~, and a long one cut in the
// middle, which keeps both ends.
const folder = computed(() => state.prefs.downloadFolder || state.downloadsFolder);
const folderName = computed(() => folder.value.split('/').filter((x) => x).pop() || folder.value);
const folderPath = computed(() => {
  const home = state.homeFolder;
  const p = home && (folder.value === home || folder.value.startsWith(`${home}/`)) ? `~${folder.value.slice(home.length)}` : folder.value;
  const most = 56;
  return p.length > most ? `${p.slice(0, 24)}…${p.slice(p.length - (most - 25))}` : p;
});

// Clear cookies when the app quits says how many sites are kept.
const quitHint = computed(() => {
  const n = state.prefs.keepCookies?.length || 0;
  return n ? `Except the ${n === 1 ? 'site' : `${n} sites`} you keep` : 'Every site\'s, as the app quits';
});

// Secure DNS (docs/secure-dns.md): the mode, the provider, which is Custom while a template
// is kept for it or the person just chose it, and the template, sent once it is valid and
// typing has paused. The last check's answer is the provider's line, an error in Secure only,
// where pages won't load; a custom one's, in Secure only, is the field's error instead.
const dnsMode = computed(() => state.prefs.secureDns || 'off');
const custom = computed(() => state.prefs.dnsProvider === 'custom' || state.dnsCustomOpen);
const dnsName = computed(() =>
  custom.value ? state.dnsCheck.host : state.dnsProviders.find((p) => p.id === state.prefs.dnsProvider)?.name || '',
);
const dnsFailing = computed(() => !!state.dnsCheck.host && !state.dnsCheck.ok && dnsMode.value === 'secure');
const providerHint = computed(() => (custom.value && dnsFailing.value ? '' : dnsStatus(state.dnsCheck, dnsName.value, dnsMode.value)));
function chooseProvider(id) {
  state.dnsCustomOpen = id === 'custom';
  if (id !== 'custom') setPref('dnsProvider', id);
  else if (validDoh(customText.value)) setPref('dnsCustom', customText.value.trim());
}
const customText = ref(state.prefs.dnsCustom || '');
watch(
  () => state.prefs.dnsCustom,
  (t) => {
    if (t && validDoh(customText.value) && customText.value.trim() !== t) return;
    customText.value = t || customText.value;
  },
);
const customTyped = ref(false);
let pause = 0;
function typeCustom(t) {
  customText.value = t;
  customTyped.value = false;
  clearTimeout(pause);
  pause = setTimeout(() => {
    customTyped.value = true;
    if (validDoh(t) && t.trim() !== state.prefs.dnsCustom) setPref('dnsCustom', t.trim());
  }, 600);
}
const customError = computed(() => {
  if (customTyped.value && customText.value.trim() && !validDoh(customText.value)) return notDoh;
  if (state.prefs.dnsProvider === 'custom' && dnsFailing.value) return dnsStatus(state.dnsCheck, state.dnsCheck.host, 'secure');
  return '';
});

// How a download is named (docs/daily-driver.md, "Naming downloads").
const sleepChoices = [
  { value: '30', label: 'After 30 minutes' },
  { value: '60', label: 'After 1 hour' },
  { value: '120', label: 'After 2 hours' },
  { value: '360', label: 'After 6 hours' },
  { value: '0', label: 'Never' },
];

const namings = [
  { value: 'auto', label: 'Automatic' },
  { value: 'title', label: 'Title and file name' },
  { value: 'file', label: "File's own name" },
];
const namingHints = {
  auto: 'A file keeps its own name unless that looks random; then it is named after its video or its page',
  title: 'Every file is named after its page and its own name, as "Title – name"',
  file: 'Every file keeps the name its site gave it',
};

const layouts = [
  { value: 'vertical', label: 'Vertical' },
  { value: 'horizontal', label: 'Horizontal' },
];

</script>

<template>
  <Row v-if="part === 'secureDns'" label="Secure DNS" :hint="dnsHints[dnsMode]" :words="dnsWords" class="dns-mode">
    <Segmented label="Secure DNS" :options="dnsModes" :model-value="dnsMode" @update:model-value="setPref('secureDns', $event)" />
  </Row>

  <Row v-else-if="part === 'dnsProvider'" label="Provider" for="dns-provider" :hint="providerHint" :class="{ 'dns-failing': dnsFailing }">
    <select id="dns-provider" :value="custom ? 'custom' : state.prefs.dnsProvider" @change="chooseProvider($event.target.value)">
      <option v-for="p in state.dnsProviders" :key="p.id" :value="p.id">{{ p.name }}</option>
      <option value="custom">Custom</option>
    </select>
  </Row>

  <Row v-else-if="part === 'dnsCustom'" v-slot="{ named }" label="Custom provider" class="dns-custom">
    <input
      v-bind="named"
      id="dns-custom"
      type="url"
      class="text-field"
      :class="{ invalid: customError }"
      :aria-invalid="customError ? 'true' : undefined"
      :aria-errormessage="customError ? 'dns-custom-error' : undefined"
      spellcheck="false"
      autocapitalize="off"
      autocomplete="off"
      placeholder="https://dns.example/dns-query{?dns}"
      :value="customText"
      @input="typeCustom($event.target.value)"
    />
    <span v-if="customError" id="dns-custom-error" class="text-field-error" role="alert">{{ customError }}</span>
  </Row>

  <Row v-else-if="part === 'theme'" label="Theme">
    <Segmented label="Theme" :options="themes" :model-value="state.theme" @update:model-value="send({ t: 'setTheme', text: $event })" />
  </Row>

  <Row v-else-if="part === 'accentColour'" label="Accent colour" class="colours">
    <Swatches
      label="Accent colour"
      custom
      :colors="framePresets"
      :model-value="state.windowColor"
      @update:model-value="send({ t: 'setFrameColor', text: $event })"
    />
  </Row>

  <!-- The picture behind the new tab: its panel opens over a new one, where it shows. -->
  <Row v-else-if="part === 'background'" label="Background" hint="The picture behind the new tab">
    <button type="button" class="text-button" @click="send({ t: 'chooseBackground' })">Choose…</button>
  </Row>

  <Row v-else-if="part === 'tabLayout'" label="Tab layout">
    <Segmented label="Tab layout" :options="layouts" :model-value="state.tabLayout" @update:model-value="send({ t: 'setTabLayout', text: $event })" />
  </Row>

  <Row v-else-if="part === 'addressBar'" label="Address bar">
    <Segmented label="Address bar" :options="positions" :model-value="state.addressBarPosition" @update:model-value="send({ t: 'setAddressBarPosition', text: $event })" />
  </Row>

  <!-- Off, the best suggestion is the nearest to the bar at the foot (docs/settings.md). -->
  <Row v-else-if="part === 'suggestionsFromTop'" v-slot="{ named }" tag="label" label="List suggestions from the top" hint="The best match is at the top, not next to the address bar">
    <input
      v-bind="named"
      type="checkbox"
      role="switch"
      class="switch"
      :checked="!!state.prefs.suggestionsFromTop"
      :aria-checked="String(!!state.prefs.suggestionsFromTop)"
      @change="setPref('suggestionsFromTop', $event.target.checked)"
    />
  </Row>

  <!-- Every shell's address bar shows the whole address at rest; on, only the site's name
       (docs/ux-guide.md, "The address at rest"). -->
  <Row v-else-if="part === 'addressSiteOnly'" v-slot="{ named }" tag="label" label="Show only the site's name" hint="The full address shows when you edit it">
    <input
      v-bind="named"
      type="checkbox"
      role="switch"
      class="switch"
      :checked="!!state.prefs.addressSiteOnly"
      :aria-checked="String(!!state.prefs.addressSiteOnly)"
      @change="setPref('addressSiteOnly', $event.target.checked)"
    />
  </Row>

  <Row v-else-if="part === 'density'" label="Density">
    <Segmented label="Density" :options="densities" :model-value="state.prefs.density || 'compact'" @update:model-value="setPref('density', $event)" />
  </Row>

  <!-- Android's shells, side by side: first whether the window's size chooses or one
       stays, then the phone shell's way of drawing, Web or Native, while a phone-sized
       window can show it, and a wide window's shell when there is more than one. A
       desktop's are the profile's, and every window loads the one chosen at once. -->
  <template v-else-if="part === 'shell' && phone">
    <Row label="Shell" hint="Switches with the window">
      <Segmented
        label="Shell"
        :options="oneShells"
        :model-value="state.androidShells.one"
        @update:model-value="send({ t: 'setOneShell', text: $event })"
      />
    </Row>
    <Row v-if="state.androidShells.phones.length > 1 && state.androidShells.one !== 'wide'" label="Phone layout">
      <Segmented
        label="Phone layout"
        :options="state.androidShells.phones.map((s) => ({ value: s.id, label: s.native ? 'Native' : 'Web' }))"
        :model-value="state.androidShells.phone"
        @update:model-value="send({ t: 'setPhoneShell', text: $event })"
      />
    </Row>
    <Row v-if="state.androidShells.wides.length > 1 && state.androidShells.one !== 'phone'" label="Wide window">
      <Segmented
        label="Wide window"
        :options="state.androidShells.wides.map((s) => ({ value: s.id, label: s.name }))"
        :model-value="state.androidShells.wide"
        @update:model-value="send({ t: 'setShell', text: $event })"
      />
    </Row>
  </template>
  <Row v-else-if="part === 'shell'" label="Shell" hint="Every window loads it" for="profile-shell">
    <select id="profile-shell" :value="state.profile.shell" @change="send({ t: 'setShell', text: $event.target.value })">
      <option v-for="s in state.profile.shells" :key="s.id" :value="s.id">{{ s.name }}</option>
    </select>
  </Row>

  <Row v-else-if="part === 'start'" label="On start, open">
    <Segmented label="On start, open" :options="starts" :model-value="state.start" @update:model-value="send({ t: 'setStart', text: $event })" />
  </Row>

  <!-- docs/sleeping-tabs.md. -->
  <Row v-else-if="part === 'sleepAfter'" label="Sleeping tabs" hint="A tab you haven't looked at for this long gives its memory back, and loads again when you open it" for="sleep-after" words="memory discard suspend unload ram">
    <select id="sleep-after" :value="String(state.prefs.sleepAfter ?? 120)" @change="setPref('sleepAfter', $event.target.value)">
      <option v-for="s in sleepChoices" :key="s.value" :value="s.value">{{ s.label }}</option>
    </select>
  </Row>

  <Row v-else-if="part === 'searchEngine'" label="Search engine" for="search-engine">
    <select id="search-engine" :value="state.searchEngine" @change="send({ t: 'setSearchEngine', text: $event.target.value })">
      <option v-for="e in state.searchEngines" :key="e.id" :value="e.id">{{ e.name }}</option>
    </select>
  </Row>

  <Row v-else-if="part === 'autoUpdate'" v-slot="{ named }" tag="label" label="Automatic updates" hint="Updates download by themselves, and apply at the next start">
    <input
      v-bind="named"
      type="checkbox"
      role="switch"
      class="switch"
      :checked="state.autoUpdate"
      :aria-checked="String(state.autoUpdate)"
      @change="send({ t: 'setAutoUpdate', on: $event.target.checked })"
    />
  </Row>

  <Row
    v-else-if="part === 'channel'"
    label="Updates from"
    :hint="state.channel === 'stable' && /-dev\./.test(state.running || '') ? 'Stays on this Dev build until a newer Stable' : 'Dev brings each change as it lands, before its full tests'"
  >
    <Segmented label="Updates from" :options="channels" :model-value="state.channel" @update:model-value="send({ t: 'setChannel', text: $event })" />
  </Row>

  <!-- Protection (docs/blocking.md): the ad blocker on every site, each site still able to
       turn it off for itself, and Safe Browsing, in the welcome's words. -->
  <Row v-else-if="part === 'blockAds'" v-slot="{ named }" tag="label" label="Block ads" hint="Ads and trackers, from public lists kept up to date">
    <input
      v-bind="named"
      type="checkbox"
      role="switch"
      class="switch"
      :checked="!!state.prefs.blockAds"
      :aria-checked="String(!!state.prefs.blockAds)"
      @change="setPref('blockAds', $event.target.checked)"
    />
  </Row>

  <!-- HTTPS first (docs/https-first.md): every http site is tried over https first either
       way; on, one with only http asks before it loads. -->
  <Row
    v-else-if="part === 'warnHttp'"
    v-slot="{ named }"
    tag="label"
    label="Warn before sites without HTTPS"
    hint="Every site is tried over HTTPS first. With this on, you're asked before one that has only HTTP"
    words="https secure connections https-only https-first"
  >
    <input
      v-bind="named"
      type="checkbox"
      role="switch"
      class="switch"
      :checked="!!state.prefs.warnHttp"
      :aria-checked="String(!!state.prefs.warnHttp)"
      @change="setPref('warnHttp', $event.target.checked)"
    />
  </Row>

  <Row v-else-if="part === 'warnDangerous'" v-slot="{ named }" tag="label" label="Warn before dangerous sites" hint="Malware and phishing, checked on this device; nothing is sent anywhere">
    <input
      v-bind="named"
      type="checkbox"
      role="switch"
      class="switch"
      :checked="!!state.prefs.warnDangerous"
      :aria-checked="String(!!state.prefs.warnDangerous)"
      @change="setPref('warnDangerous', $event.target.checked)"
    />
  </Row>

  <!-- Cookies and site storage erased as the app quits, but the sites kept, each kept from
       its page in Sites. -->
  <Row v-else-if="part === 'clearOnQuit'" v-slot="{ named }" tag="label" label="Clear cookies when the app quits" :hint="quitHint">
    <input
      v-bind="named"
      type="checkbox"
      role="switch"
      class="switch"
      :checked="!!state.prefs.clearCookiesOnQuit"
      :aria-checked="String(!!state.prefs.clearCookiesOnQuit)"
      @change="setPref('clearCookiesOnQuit', $event.target.checked)"
    />
  </Row>

  <!-- Where downloads go: Change… asks in the system's panel, through Go and the engine. -->
  <Row v-else-if="part === 'downloadFolder'" label="Save to" :hint="folderPath">
    <button v-if="state.prefs.downloadFolder" type="button" class="text-button quiet" @click="setPref('downloadFolder', '')">Use Downloads</button>
    <button type="button" class="text-button folder" :aria-label="`Save to ${folderName}, Change…`" @click="send({ t: 'chooseDownloadFolder' })">
      <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" aria-hidden="true"><path d="M2 4.25c0-.69.56-1.25 1.25-1.25h3.1l1.5 1.75h4.9c.69 0 1.25.56 1.25 1.25v6.25c0 .69-.56 1.25-1.25 1.25h-9.5C2.56 13.5 2 12.94 2 12.25z" /></svg>
      {{ folderName }}
    </button>
  </Row>

  <Row v-else-if="part === 'menuBar'" v-slot="{ named }" tag="label" label="Show menu bar" hint="Alt shows it for a moment">
    <input
      v-bind="named"
      type="checkbox"
      role="switch"
      class="switch"
      :checked="!!state.prefs.showMenuBar"
      :aria-checked="String(!!state.prefs.showMenuBar)"
      @change="setPref('showMenuBar', $event.target.checked)"
    />
  </Row>

  <!-- docs/popout-video.md. -->
  <Row v-else-if="part === 'floatVideo'" v-slot="{ named }" tag="label" label="Float videos" :hint="`A video playing with sound moves to a small window when you leave its tab${phone ? ' or the app' : ''}`" words="picture in picture pip pop out popout mini player">
    <input
      v-bind="named"
      type="checkbox"
      role="switch"
      class="switch"
      :checked="!!state.prefs.floatVideo"
      :aria-checked="String(!!state.prefs.floatVideo)"
      @change="setPref('floatVideo', $event.target.checked)"
    />
  </Row>

  <Row v-else-if="part === 'askWhereToSave'" v-slot="{ named }" tag="label" label="Ask where to save each file" hint="Each download opens the Save panel, as Save Link As does; off, files go straight to the Save to folder">
    <input
      v-bind="named"
      type="checkbox"
      role="switch"
      class="switch"
      :checked="!!state.prefs.askWhereToSave"
      :aria-checked="String(!!state.prefs.askWhereToSave)"
      @change="setPref('askWhereToSave', $event.target.checked)"
    />
  </Row>

  <!-- A select, as a choice among ways that each need a few words is (design-system.md). -->
  <Row v-else-if="part === 'nameDownloads'" label="Name downloads" :hint="namingHints[state.prefs.nameDownloads] || namingHints.auto" for="name-downloads">
    <select id="name-downloads" :value="state.prefs.nameDownloads || 'auto'" @change="setPref('nameDownloads', $event.target.value)">
      <option v-for="n in namings" :key="n.value" :value="n.value">{{ n.label }}</option>
    </select>
  </Row>

  <!-- The welcome again: marked unfinished, and the app closes, for the next start to open
       it as the first did. -->
  <Row
    v-else-if="part === 'runSetup'"
    label="Run setup again"
    hint="Closes the app. Open it again for the welcome over the whole window, as on a first start; your tabs come back under it as On start, open says."
  >
    <button type="button" class="text-button" @click="send({ t: 'welcomeAgain' })">Close the app</button>
  </Row>
</template>

<style scoped>
/* No wider than the row, and as many lines as they need. */
.colours :deep(.ui-swatches) {
  max-width: 100%;
  flex-wrap: wrap;
}

/* On a phone the colours take a line of their own. */
.touch .colours :deep(.ui-swatches) {
  flex-basis: 100%;
  flex-wrap: wrap;
}

/* Secure DNS: on a phone the mode's three parts take a line of their own, in equal parts;
   the custom template's field and its error take the whole row, under its label. */
.touch .dns-mode {
  flex-wrap: wrap;
  row-gap: 10px;
}
.touch .dns-mode :deep(.label) {
  flex-basis: 100%;
}
.touch .dns-mode :deep(.ui-segmented) {
  display: flex;
  width: 100%;
}
.touch .dns-mode :deep(.ui-segmented > *) {
  flex: 1;
}
.dns-failing :deep(.secondary) {
  color: var(--danger);
}
.dns-custom {
  flex-wrap: wrap;
  row-gap: 8px;
}
.dns-custom :deep(.label) {
  flex-basis: 100%;
}
.dns-custom .text-field {
  flex: 1 1 100%;
  min-width: 0;
}
.dns-custom .text-field-error {
  flex-basis: 100%;
  margin-top: -2px;
}

/* Save to's folder: its icon before its name. */
.folder {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
</style>
