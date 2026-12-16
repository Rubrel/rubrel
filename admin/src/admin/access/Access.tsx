import { lazy, Suspense } from "react";
import type { Session } from "../api";
import { Loading } from "../ui";
import "./access.css";
import "../lists/table.css";

// The screens of accounts, roles and the log (F-USR-01, F-USR-03): each a chunk of its own.
const Users = lazy(() => import("./UsersScreen"));
const User = lazy(() => import("./UserScreen"));
const Roles = lazy(() => import("./RolesScreen"));
const Role = lazy(() => import("./RoleScreen"));
const Import = lazy(() => import("../wpimport/ImportScreen"));
const Single = lazy(() => import("./Single"));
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
  if (page === "import") return <Import />;
  return <Single page={page} />;
}

export default function Access(props: Props) {
  return (
    <Suspense fallback={<Loading />}>
      <Page {...props} />
    </Suspense>
  );
}
