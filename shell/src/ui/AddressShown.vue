<script setup>
// A site's address as a bar shows it at rest (docs/ux-guide.md, "The address at rest"): the
// host in full ink, the rest after it muted and cut at its end. A host wider than the bar is
// cut from its start, so its end, which names who owns it, always shows, and the rest is
// hidden. parts is shownParts'. It is drawn over the field, whose own text, the whole
// address, stays for a screen reader, Copy and the drivers. AddressShown.svelte is its twin.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';

const props = defineProps({ parts: { type: Object, required: true } });
// The scheme shows whole or not at all: with no room for it and the host, it goes, and the
// rest, which gives way before it, goes with it. A scheme cut to "http:" against the host read
// as one word, "httplocalhost". The two probes give their words' widths, unclipped.
const box = ref(null);
const leadProbe = ref(null);
const hostProbe = ref(null);
const room = ref(0);
const widths = ref([0, 0]);
const measure = () => {
  room.value = box.value?.clientWidth ?? 0;
  widths.value = [leadProbe.value?.offsetWidth ?? 0, hostProbe.value?.offsetWidth ?? 0];
};
const lean = computed(() => !!props.parts.lead && widths.value[0] + widths.value[1] > room.value);
let seen;
onMounted(() => {
  seen = new ResizeObserver(measure);
  seen.observe(box.value);
  measure();
});
onBeforeUnmount(() => seen?.disconnect());
watch(() => [props.parts.lead, props.parts.host], () => requestAnimationFrame(measure), { flush: 'post' });
</script>

<template>
  <span ref="box" class="address-shown" aria-hidden="true"
    ><span v-if="parts.lead && !lean" class="lead">{{ parts.lead }}</span><span class="host"><bdi dir="ltr">{{ parts.host }}</bdi></span
    ><span v-if="parts.rest && !lean" class="rest"><bdi dir="ltr">{{ parts.rest }}</bdi></span
    ><span v-if="parts.lead" ref="leadProbe" class="probe">{{ parts.lead }}</span
    ><span v-if="parts.lead" ref="hostProbe" class="probe">{{ parts.host }}</span></span
  >
</template>

<style scoped>
.address-shown {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  overflow: hidden;
  white-space: nowrap;
  pointer-events: none;
}
.lead,
.rest {
  color: var(--muted);
}
/* The rest gives way first, then the scheme, whole: only past both is the host cut. */
.lead {
  flex: none;
}
.probe {
  position: absolute;
  visibility: hidden;
}
/* The host never gives way to the rest: it keeps its width up to the bar's, and past that
   is cut from its start, its box right to left with the host inside left to right. */
.host {
  flex: 0 0 auto;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  direction: rtl;
  text-align: left;
}
.rest {
  flex: 0 1000 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
