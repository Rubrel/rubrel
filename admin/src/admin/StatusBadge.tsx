import { l, type ListKey } from "./lists/words";
import "./status.css";

const LABELS: Record<string, ListKey> = {
  draft: "status.draft",
  in_review: "status.in_review",
  scheduled: "status.scheduled",
  published: "status.published",
  archived: "status.archived",
};

// A status is a dot and a word, never colour alone (design system).
export function StatusBadge({ status }: { status?: string }) {
  const key = status && LABELS[status];
  return (
    <span className="admin-status" data-status={status}>
      {key ? l(key) : status}
    </span>
  );
}
