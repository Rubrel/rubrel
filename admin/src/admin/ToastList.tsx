import { Button } from "@/components/ui/button";
import { Toast } from "@base-ui/react/toast";
import { XIcon } from "lucide-react";
import { t } from "./toast-words";

export function Toasts() {
  const { toasts } = Toast.useToastManager();
  return toasts.map((toast) => (
    <Toast.Root
      key={toast.id}
      toast={toast}
      className="flex items-center gap-3 rounded-md border bg-popover py-2 pr-2 pl-4 text-popover-foreground shadow-overlay data-limited:hidden"
    >
      <Toast.Title className="min-w-0 flex-1 text-sm font-medium wrap-anywhere" />
      {toast.actionProps && (
        <Toast.Action render={<Button variant="outline" size="sm" />}>{t("undo")}</Toast.Action>
      )}
      <Toast.Close aria-label={t("close")} render={<Button variant="ghost" size="icon-sm" />}>
        <XIcon aria-hidden="true" />
      </Toast.Close>
    </Toast.Root>
  ));
}
