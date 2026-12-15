import type { ReactNode } from "react";
import { Heading } from "../ui";

// The head of a list or a dashboard: the title, what the page is and how much it holds, then its one
// primary action (ADR 0060).
type Props = { title: string; hint?: string; count?: string; children?: ReactNode };

export function PageHead({ title, hint, count, children }: Props) {
  return (
    <div className="admin-head">
      <div>
        <Heading>{title}</Heading>
        <p className="admin-hint">{[count, hint].filter(Boolean).join(" · ")}</p>
      </div>
      <div className="admin-actions">{children}</div>
    </div>
  );
}
