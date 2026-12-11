import type { BlockSchema } from "./schema";
import { safeUrl } from "./safe-url";

// Characters that would change the meaning of a prop's text once inside Markdown.
const escape = (text: string) => text.replace(/([\\`*_[\]<>#|])/g, "\\$1");

// Markdown of a leaf block, for agents and `Accept: text/markdown` (ADR 0022). Only props marked
// with x-rubrel-markdown are exported: presentation props (tone, width) carry no meaning.
export function leafMarkdown(schema: BlockSchema, attrs: Record<string, unknown>): string {
  const parts: string[] = [];
  let label: string | null = null;
  let url: string | null = null;
  for (const [key, property] of Object.entries(schema.properties ?? {})) {
    const value = attrs[key];
    const role = property["x-rubrel-markdown"];
    if (!role || typeof value !== "string" || value.trim() === "") continue;
    if (role === "heading") parts.push(`## ${escape(value.trim())}`);
    if (role === "paragraph") parts.push(escape(value.trim()));
    if (role === "linkLabel") label = value.trim();
    if (role === "linkUrl") url = safeUrl(value);
  }
  if (label && url) parts.push(`[${escape(label)}](<${url.replace(/[<>\s]/g, encodeURIComponent)}>)`);
  return parts.join("\n\n");
}
