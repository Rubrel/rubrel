// The page of the device preview: it opens where the last one was left, and says where it is scrolled to.
// The frame has an opaque origin, so the admin cannot read either from outside. Nothing else is said.
(() => {
  const top = Number(new URLSearchParams(location.hash.slice(1)).get("rubrel-y"));
  const place = () => top > 0 && scrollTo({ top, behavior: "instant" });
  place();
  // Images without a size push the text down as they come.
  addEventListener("load", place, { once: true });
  addEventListener(
    "scroll",
    () => parent.postMessage({ type: "rubrel:preview-scroll", y: scrollY }, location.origin),
    { passive: true },
  );
})();
