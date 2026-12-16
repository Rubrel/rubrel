import { Badge } from "@/components/ui/badge";
import { statusName } from "./lists/words";

// A status is a dot and a word, never colour alone (design system).
export function StatusBadge({ status }: { status?: string }) {
  return (
    <Badge
      variant="outline"
      data-status={status}
      className="gap-1.5 before:size-2 before:shrink-0 before:rounded-full before:bg-rule-strong data-[status=in_review]:before:bg-warning data-[status=published]:text-success data-[status=published]:before:bg-success data-[status=scheduled]:before:bg-info"
    >
      {statusName(status)}
    </Badge>
  );
}
