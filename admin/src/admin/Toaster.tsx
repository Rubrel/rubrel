import { Toast } from "@base-ui/react/toast";
import { createRoot } from "react-dom/client";
import { flushSync } from "react-dom";
import { Toasts } from "./ToastList";
import { t } from "./toast-words";

// Spec: ADR 0089: the results of actions, in one place, announced once. Base UI's toast: a toast waits
// while it is hovered or focused, F6 reaches it from the keyboard, and nothing moves.

const manager = Toast.createToastManager();

let mounted = false;

function mount() {
  if (mounted) return;
  mounted = true;
  const host = document.body.appendChild(document.createElement("div"));
  // Drawn at once: the toast added next must find its provider listening.
  flushSync(() =>
    createRoot(host).render(
      <Toast.Provider toastManager={manager} limit={3}>
        <Toast.Portal>
          <Toast.Viewport
            aria-label={t("label")}
            className="fixed right-4 bottom-4 z-60 flex w-[min(24rem,calc(100vw-2rem))] flex-col gap-2"
          >
            <Toasts />
          </Toast.Viewport>
        </Toast.Portal>
      </Toast.Provider>,
    ),
  );
}

export function show(message: string, undo?: () => void) {
  mount();
  // The provider subscribes in an effect, which runs after the first drawing.
  setTimeout(() => {
    const id = manager.add({
      title: message,
      timeout: undo ? 10_000 : 6_000,
      actionProps: undo && {
        onClick: () => {
          manager.close(id);
          undo();
        },
      },
    });
  });
}
