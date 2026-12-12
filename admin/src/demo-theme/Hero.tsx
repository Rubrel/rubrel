import { safeUrl } from "../editor";
import { EditableText, useEditing, type BlockProps } from "../theme";

export function Hero({ attrs }: BlockProps) {
  const href = safeUrl(attrs.ctaUrl);
  const hasLabel = typeof attrs.ctaLabel === "string" && attrs.ctaLabel !== "";
  // Editors see the button as soon as it has a link, or a label to type, even before both are set.
  const button = useEditing() ? true : href !== null && hasLabel;
  return (
    <section
      className="hero"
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
