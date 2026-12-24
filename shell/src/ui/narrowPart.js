// A split's page in a list of tabs is narrow under 96px: data-narrow on it, for its sound's
// badge in place of the button (docs/popout-video.md, "A split's row"). Measured, and not a
// container query: that takes away the width a part has of its name, as in the strip.
//
// A Svelte action, use:narrowPart, and a Vue directive, v-narrow-part with vNarrowPart below.

export function narrowPart(part) {
  const watch = new ResizeObserver(() => part.toggleAttribute('data-narrow', part.offsetWidth < 96));
  watch.observe(part);
  return { destroy: () => watch.disconnect() };
}

const kept = new WeakMap();
export const vNarrowPart = {
  mounted: (el) => kept.set(el, narrowPart(el)),
  unmounted: (el) => kept.get(el).destroy(),
};
