import { safeUrl } from "../editor/safe-url";

export function Hero({ attrs }: { attrs: Record<string, unknown> }) {
  const href = safeUrl(attrs.ctaUrl);
  const label = typeof attrs.ctaLabel === "string" ? attrs.ctaLabel : "";
  return (
    <section
      className="hero"
      data-tone={String(attrs.tone ?? "paper")}
      data-full-width={attrs.fullWidth === true}
    >
      <h2>{String(attrs.headline ?? "")}</h2>
      {typeof attrs.intro === "string" && attrs.intro !== "" && <p>{attrs.intro}</p>}
      {href && label !== "" && <a href={href}>{label}</a>}
    </section>
  );
}
