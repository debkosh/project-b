<script setup>
import { hostName } from '@/names.js';
import { noticeAnswers, runNotice } from '@/sdk/notice.js';
import { onUnmounted, ref, watch } from 'vue';
import CertificateView from './CertificateView.vue';
import { pushEscape } from './escape.js';

// Over a page that failed, crashed, was blocked, has a bad certificate or is a dangerous
// site's, which otherwise shows blank (docs/daily-driver.md, docs/blocking.md): Go's
// sentence, its second line, and its actions as buttons, the primary one first. An alert,
// on the bar's colour, filling its place: the caller puts it over the tab's page and marks
// it the shell's. A certificate's notice has View certificate after Go's actions, which shows
// the certificate that failed over the notice (docs/cert-error-page.md); a wrong clock's has
// a clock for its mark.
const props = defineProps({ tab: Object });

const showCert = ref(false);
watch(() => props.tab.id, () => (showCert.value = false));
let pop = null;
watch(showCert, (on) => {
  if (on) pop = pushEscape(() => (showCert.value = false));
  else if (pop) (pop(), (pop = null));
});
onUnmounted(() => pop && pop());
const host = () => {
  try {
    return hostName(new URL(props.tab.url).origin);
  } catch {
    return '';
  }
};
</script>

<template>
  <div class="ui-notice" role="alert" :data-kind="tab.notice.kind">
    <svg v-if="tab.notice.kind === 'clock'" class="ui-notice-mark" width="32" height="32" viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <circle cx="16" cy="16" r="12" />
      <path d="M16 9v7l4.5 3" />
    </svg>
    <svg v-else class="ui-notice-mark" width="32" height="32" viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <path d="M16 5 29 27H3z" />
      <path d="M16 13v7M16 23.5v.01" />
    </svg>
    <p class="ui-notice-title">{{ tab.notice.title }}</p>
    <p v-if="tab.notice.detail" class="ui-notice-detail">{{ tab.notice.detail }}</p>
    <div v-if="tab.notice.actions.length" class="ui-notice-actions">
      <button
        v-for="a in noticeAnswers(tab.notice)"
        :key="a.id"
        type="button"
        class="text-button"
        :class="{ primary: a.primary, quiet: a.id === 'proceed', 'ui-notice-past': a.id === 'proceed' }"
        @click="runNotice(tab, a.id)"
      >{{ a.title }}</button>
    </div>
    <button v-if="tab.notice.kind === 'certificate' && tab.certificate" type="button" class="ui-notice-link" data-notice-certificate @click="showCert = true">View certificate</button>
    <div v-if="showCert && tab.certificate" class="ui-notice-cert" role="dialog" aria-label="Certificate">
      <CertificateView :cert="tab.certificate" :host="host()" @back="showCert = false" />
    </div>
  </div>
</template>

<style>
.ui-notice {
  position: absolute;
  inset: 0;
  z-index: 2;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 24px;
  box-sizing: border-box;
  background: var(--bar);
  color: var(--text);
  text-align: center;
}

.ui-notice-mark {
  color: var(--muted);
}

/* A bad certificate and a dangerous site are warnings, the mark in --danger; Go back stays
   the accent's primary, so the safe way out is the one that stands out. */
.ui-notice[data-kind='certificate'] .ui-notice-mark,
.ui-notice[data-kind='unsafe'] .ui-notice-mark {
  color: var(--danger);
}

.ui-notice-title {
  margin: 8px 0 0;
  font-size: calc(15 * var(--capped-rem) / 16);
  font-weight: 600;
}

.ui-notice-detail {
  max-width: 420px;
  margin: 0;
  color: var(--muted);
  font-size: calc(13 * var(--capped-rem) / 16);
  line-height: 1.45;
  overflow-wrap: anywhere;
}

.ui-notice-actions {
  display: flex;
  gap: 8px;
  margin-top: 12px;
}

/* The way past a warning, Open anyway or Continue to site: muted words, last in the row, the
   quietest answer (docs/ux-guide.md). */
.ui-notice-past {
  color: var(--muted);
}

/* View certificate: a quiet link under the answers, a way to look rather than to go on. */
.ui-notice-link {
  margin-top: 4px;
  padding: 4px 8px;
  border: 0;
  background: none;
  color: var(--accent);
  font: inherit;
  font-size: calc(13 * var(--capped-rem) / 16);
  cursor: pointer;
}

.ui-notice-link:focus-visible {
  outline: none;
  border-radius: 6px;
  box-shadow: var(--focus-ring);
}

/* The certificate over the notice, as the site panel shows it, centred in the page's place. */
.ui-notice-cert {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  width: 360px;
  max-width: calc(100% - 16px);
  max-height: calc(100% - 16px);
  overflow-y: auto;
  box-sizing: border-box;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 8px;
  box-shadow: var(--shadow-float);
  text-align: left;
}
</style>
