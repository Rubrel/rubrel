import { safeUrl } from "../editor/safe-url";
import type { BlockProps } from "../theme/types";

export function Hero({ attrs, className, id }: BlockProps) {
  const href = safeUrl(attrs.ctaUrl);
  const label = typeof attrs.ctaLabel === "string" ? attrs.ctaLabel : "";
  return (
    <section
      className={className ? `hero ${className}` : "hero"}
      id={id}
      data-variant={typeof attrs.variant === "string" ? attrs.variant : undefined}
      data-full-width={attrs.fullWidth === true}
    >
      <h2>{String(attrs.headline ?? "")}</h2>
      {typeof attrs.intro === "string" && attrs.intro !== "" && <p>{attrs.intro}</p>}
      {href && label !== "" && <a href={href}>{label}</a>}
    </section>
  );
}
