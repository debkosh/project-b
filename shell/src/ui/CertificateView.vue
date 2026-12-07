<script setup>
import { computed, ref, watch } from 'vue';
import { certificateFields, certificateText, copyText, namesShown, pairs } from '@/sdk/certificate.js';

// A certificate, as the site panel's Certificate row and a certificate notice's View
// certificate show it (docs/cert-error-page.md): whether it is valid, the chain as a path to
// choose from, the site's own first, and the chosen one's fields, Issued to to fingerprint,
// with Copy on the serial and fingerprint and Copy all at the foot. Go words it all; the
// view lays it out. The caller places it; Back closes it.
const props = defineProps({ cert: Object, host: String });
const emit = defineEmits(['back']);

const chosen = ref(0);
watch(() => props.cert, () => (chosen.value = 0));
const c = computed(() => props.cert.chain[Math.min(chosen.value, props.cert.chain.length - 1)]);
const fields = computed(() => certificateFields(c.value));
const allNames = ref(false);
watch(chosen, () => (allNames.value = false));
const names = computed(() => {
  const n = c.value.names || [];
  return allNames.value ? n : n.slice(0, namesShown);
});
const more = computed(() => (c.value.names?.length || 0) - names.value.length);

// The copied row says so for a moment.
const copied = ref('');
let timer = 0;
function copy(label, text) {
  copyText(text);
  copied.value = label;
  clearTimeout(timer);
  timer = setTimeout(() => (copied.value = ''), 1500);
}
</script>

<template>
  <div class="ui-cert" role="region" aria-label="Certificate">
    <div class="ui-cert-head">
      <button type="button" class="icon-button" aria-label="Back" title="Back" @click="emit('back')">
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M10 3.5 5.5 8l4.5 4.5" />
        </svg>
      </button>
      <h2>Certificate</h2>
    </div>

    <p class="ui-cert-status" :class="{ bad: !cert.valid }">
      <svg v-if="cert.valid" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
        <rect x="3.25" y="7" width="9.5" height="6.5" rx="1.5" />
        <path d="M5.5 7V5a2.5 2.5 0 0 1 5 0v2" />
      </svg>
      <svg v-else width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M8 2.5 14 13H2zM8 6.5v3M8 11.2v.1" />
      </svg>
      <span>{{ cert.valid ? 'Valid, and from an authority this device trusts' : `Not valid: ${cert.problem}` }}</span>
    </p>

    <ol v-if="cert.chain.length > 1" class="ui-cert-chain" aria-label="Certificate chain">
      <li v-for="(e, i) in cert.chain" :key="i" :style="{ '--depth': cert.chain.length - 1 - i }">
        <button type="button" :aria-current="i === chosen ? 'true' : undefined" @click="chosen = i">
          <span class="name">{{ e.name }}</span>
          <span class="role">{{ i === 0 ? 'This site' : i === cert.chain.length - 1 ? 'Root' : 'Issuer' }}</span>
        </button>
      </li>
    </ol>

    <dl class="ui-cert-fields">
      <div v-for="f in fields" :key="f.label" class="ui-cert-field">
        <dt>{{ f.label }}</dt>
        <dd :class="{ danger: f.danger, mono: f.mono }">
          <span v-if="f.mono" class="value"><template v-for="(p, i) in pairs(f.value)" :key="i">{{ p }}<wbr /></template></span>
          <span v-else class="value">{{ f.value }}</span>
          <span v-if="f.sub" class="sub">{{ f.sub }}</span>
        </dd>
        <button v-if="f.copy" type="button" class="text-button quiet ui-cert-copy" :aria-label="`Copy ${f.label}`" @click="copy(f.label, f.value)">
          {{ copied === f.label ? 'Copied' : 'Copy' }}
        </button>
      </div>
      <div v-if="c.names?.length" class="ui-cert-field">
        <dt>Names it covers</dt>
        <dd>
          <span v-for="n in names" :key="n" class="value">{{ n }}</span>
          <button v-if="more > 0" type="button" class="ui-cert-more" @click="allNames = true">and {{ more }} more</button>
        </dd>
      </div>
    </dl>

    <div class="ui-cert-foot">
      <button type="button" class="text-button" @click="copy('all', certificateText(cert, host))">
        {{ copied === 'all' ? 'Copied' : 'Copy all' }}
      </button>
    </div>
  </div>
</template>

<style>
.ui-cert {
  color: var(--text);
}

.ui-cert-head {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 8px 12px 4px 8px;
}

.ui-cert-head h2 {
  margin: 0;
  font-size: calc(14rem / 16);
  font-weight: 600;
}

.ui-cert-status {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin: 0;
  padding: 4px 16px 10px;
  font-size: calc(12rem / 16);
  color: var(--muted);
}

.ui-cert-status svg {
  flex: none;
  color: var(--icon);
}

.ui-cert-status.bad,
.ui-cert-status.bad svg {
  color: var(--danger);
}

/* The chain as a path from the root down to the site, each a step in from the one above:
   the order a person reads trust in, and the order Chromium's own viewer shows. */
.ui-cert-chain {
  display: flex;
  flex-direction: column-reverse;
  margin: 0;
  padding: 6px 8px;
  list-style: none;
  border-top: 1px solid var(--line);
}

.ui-cert-chain button {
  display: flex;
  align-items: baseline;
  gap: 8px;
  width: 100%;
  min-height: 30px;
  padding: 4px 8px 4px calc(8px + var(--depth) * 14px);
  border: 0;
  border-radius: 6px;
  background: none;
  color: var(--text);
  font: inherit;
  font-size: calc(13rem / 16);
  text-align: left;
  cursor: pointer;
}

.ui-cert-chain button:hover {
  background: var(--accent-tint);
}

.ui-cert-chain button[aria-current='true'] {
  background: var(--accent-soft);
  font-weight: 500;
}

.ui-cert-chain .name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ui-cert-chain .role {
  flex: none;
  font-size: calc(12rem / 16);
  font-weight: 400;
  color: var(--muted);
}

.ui-cert-fields {
  margin: 0;
  padding: 4px 0 8px;
  border-top: 1px solid var(--line);
}

.ui-cert-field {
  display: grid;
  grid-template-columns: 1fr auto;
  align-items: start;
  column-gap: 8px;
  padding: 6px 16px;
}

.ui-cert-field dt {
  grid-column: 1 / -1;
  font-size: calc(12rem / 16);
  color: var(--muted);
}

.ui-cert-field dd {
  display: flex;
  flex-direction: column;
  min-width: 0;
  margin: 1px 0 0;
  font-size: calc(13rem / 16);
  overflow-wrap: anywhere;
}

.ui-cert-field dd.danger {
  color: var(--danger);
}

/* Hex in colon pairs reads in columns, so two fingerprints can be checked side by side. */
.ui-cert-field dd.mono {
  overflow-wrap: normal;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: calc(12rem / 16);
  line-height: 1.5;
}

.ui-cert-field .sub {
  font-size: calc(12rem / 16);
  color: var(--muted);
}

.ui-cert-copy {
  align-self: start;
}

.ui-cert-more {
  align-self: flex-start;
  padding: 0;
  border: 0;
  background: none;
  color: var(--accent);
  font: inherit;
  font-size: calc(12rem / 16);
  cursor: pointer;
}

.ui-cert-foot {
  display: flex;
  justify-content: flex-end;
  border-top: 1px solid var(--line);
  padding: 8px;
}
</style>
