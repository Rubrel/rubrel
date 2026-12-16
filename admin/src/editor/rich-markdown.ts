import { readRich, type RichMark, type RichText } from "../theme/rich";

// Rich prop text as inline Markdown (ADR 0022). core/richtext writes the same in Go, and both are tested
// on core/richtext/testdata/corpus.json.

export const escapeMarkdown = (text: string) => text.replace(/([\\`*_[\]<>#|])/g, "\\$1");

const DELIMITER = { bold: "**", italic: "*" } as const;

const closing = (mark: RichMark) =>
  mark.type === "link"
    ? `](<${mark.attrs.href.replace(/[<>\s]/g, encodeURIComponent)}>)`
    : DELIMITER[mark.type as keyof typeof DELIMITER];
const opening = (mark: RichMark) =>
  mark.type === "link" ? "[" : DELIMITER[mark.type as keyof typeof DELIMITER];

// A code span is delimited by more backticks than it holds, padded when it starts or ends with one.
function codeSpan(text: string): string {
  let fence = "`";
  while ((text.match(/`+/g) ?? ([] as string[])).includes(fence)) fence += "`";
  const pad = text.startsWith("`") || text.endsWith("`") ? " " : "";
  return `${fence}${pad}${text}${pad}${fence}`;
}

const same = (a: RichMark, b: RichMark | undefined) => JSON.stringify(a) === JSON.stringify(b);

// How many of the open marks the next run shares, from the outermost.
function shared(open: RichMark[], marks: RichMark[]): number {
  let keep = 0;
  while (keep < marks.length && same(marks[keep] as RichMark, open[keep])) keep += 1;
  return keep;
}

// Marks stay open across neighbouring nodes that share them. Spaces go outside the delimiters, or
// Markdown would not read them as delimiters.
export function richMarkdown(value: unknown): string {
  const nodes: RichText = readRich(value);
  let out = "";
  let open: RichMark[] = [];
  let spaces = "";
  const closeFrom = (index: number) => {
    for (const mark of open.slice(index).reverse()) out += closing(mark);
    open = open.slice(0, index);
  };
  for (const node of nodes) {
    const code = node.marks?.[0]?.type === "code";
    const marks = code ? [] : (node.marks ?? []);
    const [, lead = "", body = "", trail = ""] = /^(\s*)([\s\S]*?)(\s*)$/.exec(node.text) ?? [];
    if (body === "") {
      spaces += node.text;
      continue;
    }
    const keep = shared(open, marks);
    closeFrom(keep);
    out += spaces + lead;
    for (const mark of marks.slice(keep)) out += opening(mark);
    open = marks;
    out += code ? codeSpan(body) : escapeMarkdown(body);
    spaces = trail;
  }
  closeFrom(0);
  return (out + spaces).trim();
}
