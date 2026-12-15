import { lazy, Suspense } from "react";
import type { Session } from "../api";
import { m as common } from "../messages";
import "./access.css";
import "../lists/table.css";

// The screens of accounts, roles and the log (F-USR-01, F-USR-03): each a chunk of its own.
const Users = lazy(() => import("./UsersScreen"));
const User = lazy(() => import("./UserScreen"));
const Roles = lazy(() => import("./RolesScreen"));
const Role = lazy(() => import("./RoleScreen"));
const Audit = lazy(() => import("./AuditScreen"));
const Profile = lazy(() => import("./ProfileScreen"));
const Webhooks = lazy(() => import("../webhooks/WebhooksScreen"));
const HelpTexts = lazy(() => import("../help/HelpScreen"));
const Ungranted = lazy(() => import("./Ungranted"));

type Props = { page: string; id?: string; session: Session };

function Page({ page, id, session }: Props) {
  if (page === "users") return id ? <User key={id} id={id} self={session.user.id} /> : <Users />;
  if (page === "roles")
    return id ? (
      <Role key={id} handle={id} />
    ) : (
      <>
        <Roles />
        <Ungranted />
      </>
    );
  if (page === "audit") return <Audit />;
  if (page === "webhooks") return <Webhooks />;
  if (page === "help") return <HelpTexts />;
  return <Profile />;
}

export default function Access(props: Props) {
  return (
    <Suspense fallback={<p role="status">{common("session.loading")}</p>}>
      <Page {...props} />
    </Suspense>
  );
}
