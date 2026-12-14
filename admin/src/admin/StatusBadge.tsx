import { m } from "./messages";

// A status is words, never colour alone (design system).
export function StatusBadge({ status }: { status?: string }) {
  const label =
    status === "draft" ? m("status.draft") : status === "published" ? m("status.published") : status;
  return (
    <span className="admin-status" data-status={status}>
      {label}
    </span>
  );
}
