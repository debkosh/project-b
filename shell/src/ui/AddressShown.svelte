<script>
  // A site's address as a bar shows it at rest (docs/ux-guide.md, "The address at rest"):
  // the host in full ink, the rest after it muted and cut at its end. A host wider than the
  // bar is cut from its start, so its end, which names who owns it, always shows, and the
  // rest is hidden. parts is shownParts'. It is drawn over the field, whose own text, the
  // whole address, stays for a screen reader, Copy and the drivers. AddressShown.vue is its
  // twin.
  let { parts } = $props();
  // The scheme shows whole or not at all: with no room for it and the host, it goes, and the
  // rest, which gives way before it, goes with it. A scheme cut to "http:" against the host
  // read as one word, "httplocalhost". The two probes give their words' widths, unclipped.
  let room = $state(0);
  let leadWidth = $state(0);
  let hostWidth = $state(0);
  const lean = $derived(!!parts.lead && leadWidth + hostWidth > room);
</script>

<span class="address-shown" aria-hidden="true" bind:clientWidth={room}
  >{#if parts.lead && !lean}<span class="lead">{parts.lead}</span>{/if}<span class="host"><bdi dir="ltr">{parts.host}</bdi></span
  >{#if parts.rest && !lean}<span class="rest"><bdi dir="ltr">{parts.rest}</bdi></span>{/if}{#if parts.lead}<span
      class="probe" bind:offsetWidth={leadWidth}>{parts.lead}</span><span class="probe" bind:offsetWidth={hostWidth}>{parts.host}</span
    >{/if}</span
>

<style>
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
  /* The host never gives way to the rest: it keeps its width up to the bar's, and past
     that is cut from its start, its box right to left with the host inside left to right. */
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
