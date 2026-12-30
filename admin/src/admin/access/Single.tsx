import { createElement, lazy, type ComponentType } from "react";

// The screens that need nothing but their name, apart so that the router of the accounts stays small
// as screens are added (ADR 0079): each is still a chunk of its own.
const screens: Record<string, ComponentType> = {
  audit: lazy(() => import("./AuditScreen")),
  webhooks: lazy(() => import("../webhooks/WebhooksScreen")),
  help: lazy(() => import("../help/HelpScreen")),
};
const Profile = lazy(() => import("./ProfileScreen"));

// Not JSX, which would add the JSX runtime to the imports of this one line.
export default function Single({ page }: { page: string }) {
  return createElement(screens[page] ?? Profile);
}
