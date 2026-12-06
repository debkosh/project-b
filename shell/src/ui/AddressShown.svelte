<script>
  // A site's address as a bar shows it at rest (docs/ux-guide.md, "The address at rest"):
  // the host in full ink, the rest after it muted and cut at its end. A host wider than the
  // bar is cut from its start, so its end, which names who owns it, always shows, and the
  // rest is hidden. parts is shownParts'. It is drawn over the field, whose own text, the
  // whole address, stays for a screen reader, Copy and the drivers. AddressShown.vue is its
  // twin.
  let { parts } = $props();
</script>

<span class="address-shown" aria-hidden="true"
  >{#if parts.lead}<span class="lead">{parts.lead}</span>{/if}<span class="host"><bdi dir="ltr">{parts.host}</bdi></span
  >{#if parts.rest}<span class="rest"><bdi dir="ltr">{parts.rest}</bdi></span>{/if}</span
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
  /* The rest gives way first, then the scheme: only past both is the host cut. */
  .lead {
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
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
