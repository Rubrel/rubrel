import { format } from "../i18n";

// The words of the toasts, fetched with the first one.
const words = { undo: "Undo", close: "Dismiss", label: "Notifications" };

export const t = (key: keyof typeof words) => format(words[key]);
