import { m, type AdminKey } from "./messages";

const LABELS: Record<string, AdminKey> = {
  draft: "status.draft",
  in_review: "status.in_review",
  scheduled: "status.scheduled",
  published: "status.published",
  archived: "status.archived",
};

// A status is words, never colour alone (design system).
export function StatusBadge({ status }: { status?: string }) {
  const key = status && LABELS[status];
  return (
    <span className="admin-status" data-status={status}>
      {key ? m(key) : status}
    </span>
  );
}
