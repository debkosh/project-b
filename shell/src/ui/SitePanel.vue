<script setup>
import { hostName } from '@/names.js';
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { forgetHttpAllowed, framesNote, httpAllowedUntil, linkChoices, openBlockedPopup, openMediaSettings, openPopupWord, openSiteSettings, osOffNote, popupChoices, popupsNote, permissionWord, reloadPage, setSiteSetting, siteOrigin, siteSetting, siteTranslate, sparkNames, translateChoices } from '@/sdk/sites.js';
import { certificateRow } from '@/sdk/certificate.js';
import CertificateView from './CertificateView.vue';
import Segmented from './Segmented.vue';
import { pushEscape } from './escape.js';

// The site panel (docs/site-features.md): what the address field's site icon opens over the
// page, for the active tab's site. Its host and connection; its certificate, a row that opens
// the certificate's view in the panel's place (docs/cert-error-page.md); the ad blocker, with what it
// kept from this page; whether sparks run on the site; links to other sites; pop-ups, with
// those blocked on this page and Open it; Translate, Offer or Never; the permissions; an http
// site allowed without HTTPS, with Remove; HTTP/3, at the foot;
// and Details, to settings. A choice sits on its row's right, and a permission's state is a
// status word in --muted (docs/design-system.md). Every change goes to Go, which answers with the site's new
// settings. The root floats over the page: the caller marks it the shell's, places it, and
// closes it on close (Escape, Details).
const props = defineProps({ tab: Object, site: Object, page: { type: String, default: '' } });
const emit = defineEmits(['close']);

const origin = computed(() => siteOrigin(props.tab));
const host = computed(() => {
  try {
    return hostName(origin.value);
  } catch {
    return origin.value;
  }
});
// A site the dangerous sites' lists name is never shown as secure: its first line says
// which list named it.
const secure = computed(() => props.tab.connection === 'secure' && !props.tab.danger);
const connection = computed(() => {
  const d = props.tab.danger;
  if (d) return `Dangerous: ${d.list} lists it as a ${d.kind} site`;
  if (secure.value) return 'Connection is secure';
  return props.tab.connectionNote ? `Not secure: ${props.tab.connectionNote}` : 'Not secure';
});

const ads = computed(() => siteSetting(props.site, 'ads'));
const links = computed(() => siteSetting(props.site, 'links'));
const popups = computed(() => siteSetting(props.site, 'popups'));
// Translate, Offer or Never, while the page isn't in a language the person reads or the
// site has said Never (docs/translate.md).
const translate = computed(() => siteTranslate(props.tab, props.site));
// The permissions the site has set.
const permissions = computed(() => (props.site?.settings || []).filter((s) => !s.choices && s.value));
const sparksOn = computed(() => siteSetting(props.site, 'sparks'));
// HTTP/3, only for an https site, the one kind HTTP/3 reaches (docs/http3.md).
const http3 = computed(() => (origin.value.startsWith('https://') ? siteSetting(props.site, 'http3') : null));
// The sparks that run here while the site's sparks are on, by name.
const sparks = computed(() => props.site?.sparks || []);

// The certificate's row, and its view while open: the panel's own page, Back returns.
const cert = computed(() => certificateRow(props.tab.certificate));
const showCert = ref(props.page === 'certificate' && !!props.tab.certificate);

// The blocker and a spark change what a page gets as it loads.
const reload = ref(false);

function setAds(on) {
  setSiteSetting(origin.value, 'ads', on ? 'on' : 'off');
  reload.value = true;
}
function setSparks(on) {
  setSiteSetting(origin.value, 'sparks', on ? 'on' : 'off');
  reload.value = true;
}
function setHttp3(on) {
  setSiteSetting(origin.value, 'http3', on ? 'on' : 'off');
  reload.value = true;
}
function reloadNow() {
  reloadPage();
  reload.value = false;
}
function details() {
  emit('close');
  openSiteSettings();
}
function openPopup() {
  emit('close');
  openBlockedPopup();
}


let pop = null;
// Escape leaves the certificate's view first, then closes the panel.
onMounted(() => (pop = pushEscape(() => (showCert.value ? (showCert.value = false) : emit('close')))));
onUnmounted(() => pop());
</script>

<template>
  <div class="ui-site-panel" role="dialog" :aria-label="`Site settings for ${host}`">
    <CertificateView v-if="showCert && tab.certificate" :cert="tab.certificate" :host="host" @back="showCert = false" />
    <template v-else>
      <div class="ui-site-head">
        <svg v-if="secure" class="ui-site-glyph" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
          <rect x="3.25" y="7" width="9.5" height="6.5" rx="1.5" />
          <path d="M5.5 7V5a2.5 2.5 0 0 1 5 0v2" />
        </svg>
        <svg v-else class="ui-site-glyph insecure" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M8 2.5 14 13H2zM8 6.5v3M8 11.2v.1" />
        </svg>
        <div>
          <h2 class="ui-site-host">{{ host }}</h2>
          <p class="ui-site-note">{{ connection }}</p>
        </div>
      </div>

      <div v-if="cert" class="ui-site-group">
        <button type="button" class="ui-site-row ui-site-link" data-site-certificate @click="showCert = true">
          <span class="ui-site-text">
            <span :class="{ 'ui-site-danger': !tab.certificate.valid }">{{ cert.title }}</span>
            <small v-if="cert.note">{{ cert.note }}</small>
          </span>
          <svg class="ui-site-chevron" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M6 3.5 10.5 8 6 12.5" />
          </svg>
        </button>
      </div>

      <div class="ui-site-group">
        <label v-if="ads" class="ui-site-row">
          <span class="ui-site-text">
            <span>Ad blocker</span>
            <small v-if="ads.value === 'on'" id="ui-site-ads-note">{{ tab.adsBlocked || 0 }} blocked on this page</small>
          </span>
          <input
            type="checkbox"
            role="switch"
            class="switch"
            aria-label="Ad blocker"
            :aria-describedby="ads.value === 'on' ? 'ui-site-ads-note' : undefined"
            :checked="ads.value === 'on'"
            :aria-checked="String(ads.value === 'on')"
            @change="setAds($event.target.checked)"
          />
        </label>
        <div v-if="tab.framesStopped" class="ui-site-row" data-site-frames>
          <span class="ui-site-text">
            <span>{{ framesNote(tab).words }}</span>
            <small v-if="framesNote(tab).sites">{{ framesNote(tab).sites }}</small>
          </span>
        </div>
        <label v-if="sparksOn && sparks.length" class="ui-site-row">
          <span class="ui-site-text">
            <span>Sparks</span>
            <small id="ui-site-sparks-note">{{ sparkNames(sparks) }}</small>
          </span>
          <input
            type="checkbox"
            role="switch"
            class="switch"
            aria-label="Sparks"
            aria-describedby="ui-site-sparks-note"
            :checked="sparksOn.value === 'on'"
            :aria-checked="String(sparksOn.value === 'on')"
            @change="setSparks($event.target.checked)"
          />
        </label>
        <div v-if="links" class="ui-site-row">
          <span class="ui-site-text">
            <span id="ui-site-links">Links to other sites</span>
          </span>
          <Segmented :model-value="links.value" :options="linkChoices" label="Links to other sites" @update:model-value="(v) => setSiteSetting(origin, 'links', v)" />
        </div>
        <div v-if="popups" class="ui-site-row">
          <span class="ui-site-text">
            <span>Pop-ups</span>
            <small v-if="tab.popupsBlocked" id="ui-site-popups-note">{{ popupsNote(tab) }}</small>
            <button v-if="tab.popupsBlocked && tab.blockedPopup" type="button" class="ui-site-inline" @click="openPopup">{{ openPopupWord(tab.popupsBlocked) }}</button>
          </span>
          <Segmented :model-value="popups.value" :options="popupChoices" label="Pop-ups" @update:model-value="(v) => setSiteSetting(origin, 'popups', v)" />
        </div>
        <div v-if="translate" class="ui-site-row" data-site-translate>
          <span class="ui-site-text">
            <span>Translate</span>
          </span>
          <Segmented :model-value="translate.value" :options="translateChoices" label="Translate" @update:model-value="(v) => setSiteSetting(origin, 'translate', v)" />
        </div>
      </div>

      <div v-if="permissions.length" class="ui-site-group" role="group" aria-label="Permissions">
        <div v-for="p in permissions" :key="p.kind" class="ui-site-row">
          <span class="ui-site-text">
            <span>{{ p.title }}</span>
            <small v-if="osOffNote(p)">{{ osOffNote(p) }}</small>
          </span>
          <button v-if="osOffNote(p)" type="button" class="text-button" @click="openMediaSettings(p.kind)">Open settings</button>
          <span class="ui-site-value">{{ permissionWord(p.value) }}</span>
        </div>
      </div>

      <!-- A site allowed without HTTPS (docs/https-first.md): until when, and Remove. -->
      <div v-if="httpAllowedUntil(tab)" class="ui-site-group" data-site-http-allowed>
        <div class="ui-site-row">
          <span class="ui-site-text">
            <span>Allowed without HTTPS</span>
            <small>{{ httpAllowedUntil(tab) }}</small>
          </span>
          <button type="button" class="text-button" @click="forgetHttpAllowed(tab)">Remove</button>
        </div>
      </div>

      <div v-if="http3" class="ui-site-group">
        <label class="ui-site-row">
          <span class="ui-site-text">
            <span>Use HTTP/3</span>
            <small v-if="http3.value === 'off'" id="ui-site-http3-note">This site loads without HTTP/3</small>
          </span>
          <input
            type="checkbox"
            role="switch"
            class="switch"
            aria-label="Use HTTP/3"
            :aria-describedby="http3.value === 'off' ? 'ui-site-http3-note' : undefined"
            :checked="http3.value === 'on'"
            :aria-checked="String(http3.value === 'on')"
            @change="setHttp3($event.target.checked)"
          />
        </label>
      </div>

      <div class="ui-site-foot">
        <span>{{ reload ? 'Changes apply when the page reloads' : '' }}</span>
        <button v-if="reload" type="button" class="text-button" @click="reloadNow">Reload</button>
        <button type="button" class="text-button" @click="details">Details</button>
      </div>
    </template>
  </div>
</template>

<style>
.ui-site-panel {
  width: 360px;
  max-width: calc(100vw - 16px);
  max-height: calc(100vh - 80px);
  overflow-y: auto;
  box-sizing: border-box;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 8px;
  box-shadow: var(--shadow-float);
  color: var(--text);
}

.ui-site-head {
  display: flex;
  gap: 10px;
  padding: 14px 16px 10px;
}

.ui-site-glyph {
  flex: none;
  margin-top: 2px;
  color: var(--icon);
}

.ui-site-glyph.insecure {
  color: var(--danger);
}

.ui-site-host {
  margin: 0;
  font-size: calc(14rem / 16);
  font-weight: 600;
  overflow-wrap: anywhere;
}

.ui-site-note {
  margin: 2px 0 0;
  font-size: calc(12rem / 16);
  color: var(--muted);
}

.ui-site-group {
  border-top: 1px solid var(--line);
  padding: 4px 0;
}

.ui-site-row {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 40px;
  padding: 4px 16px;
  font-size: calc(13rem / 16);
}

/* An action on a line of its own under a note, in the note's size. */
.ui-site-inline {
  align-self: flex-start;
  padding: 0;
  border: 0;
  background: none;
  color: var(--accent);
  font: inherit;
  font-size: calc(12rem / 16);
  cursor: pointer;
}

.ui-site-text {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
  display: flex;
  flex-direction: column;
}

.ui-site-text small {
  font-size: calc(12rem / 16);
  color: var(--muted);
}

.ui-site-value {
  font-size: calc(12rem / 16);
  color: var(--muted);
}

.ui-site-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  border-top: 1px solid var(--line);
  padding: 8px 8px 8px 16px;
  font-size: calc(12rem / 16);
  color: var(--muted);
}

.ui-site-foot > span {
  flex: 1;
}

/* A row that opens a page of the panel's own, the certificate's: the whole row is the button,
   with a chevron at its end. */
.ui-site-link {
  width: 100%;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  font-size: calc(13rem / 16);
  text-align: left;
  cursor: pointer;
}

.ui-site-link:hover {
  background: var(--accent-tint);
}

.ui-site-link:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring-inset);
}

.ui-site-danger {
  color: var(--danger);
}

.ui-site-chevron {
  flex: none;
  color: var(--muted);
}
</style>
