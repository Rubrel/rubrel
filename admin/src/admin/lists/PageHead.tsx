import type { ReactNode } from "react";
import { Heading } from "../ui";

// The head of a list or a dashboard: the title, what the page is and how much it holds, then its one
// primary action (ADR 0060).
type Props = { title: string; hint?: string; count?: string; children?: ReactNode };

export function PageHead({ title, hint, count, children }: Props) {
  return (
    <div className="flex w-full flex-wrap items-center justify-between gap-x-4 gap-y-3">
      <div>
        <Heading>{title}</Heading>
        <p className="mt-1 text-muted-foreground empty:hidden">{[count, hint].filter(Boolean).join(" · ")}</p>
      </div>
      <div className="flex flex-wrap gap-2">{children}</div>
    </div>
  );
}
