import { EditableText, useEditing, type BlockProps } from "../theme";
import { safeUrl } from "../theme/safe-url";

export function Hero({ attrs, className, id }: BlockProps) {
  const href = safeUrl(attrs.ctaUrl);
  // Editors see the button as soon as it has a link, or a label to type, even before both are set.
  const labelled = typeof attrs.ctaLabel === "string" && attrs.ctaLabel !== "";
  const button = useEditing() || (href !== null && labelled);
  return (
    <section
      className={className ? `hero ${className}` : "hero"}
      id={id}
      data-variant={typeof attrs.variant === "string" ? attrs.variant : undefined}
      data-full-width={attrs.fullWidth === true}
    >
      <EditableText prop="headline" as="h2" />
      <EditableText prop="intro" as="p" />
      {button && (
        <a href={href ?? undefined}>
          <EditableText prop="ctaLabel" />
        </a>
      )}
    </section>
  );
}
