import { Badge } from "@/components/ui/badge";
import { l, type ListKey } from "./lists/words";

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
    <Badge
      variant="outline"
      data-status={status}
      className="gap-1.5 before:size-2 before:shrink-0 before:rounded-full before:bg-rule-strong data-[status=in_review]:before:bg-warning data-[status=published]:text-success data-[status=published]:before:bg-success data-[status=scheduled]:before:bg-info"
    >
      {key ? l(key) : status}
    </Badge>
  );
}
