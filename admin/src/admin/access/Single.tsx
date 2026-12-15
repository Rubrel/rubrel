import { lazy, type ComponentType } from "react";

// The screens that need nothing but their name, apart so that the router of the accounts stays small
// as screens are added (ADR 0079): each is still a chunk of its own.
const screens: Record<string, ComponentType> = {
  audit: lazy(() => import("./AuditScreen")),
  webhooks: lazy(() => import("../webhooks/WebhooksScreen")),
  help: lazy(() => import("../help/HelpScreen")),
};
const Profile = lazy(() => import("./ProfileScreen"));

export default function Single({ page }: { page: string }) {
  const Screen = screens[page] ?? Profile;
  return <Screen />;
}
