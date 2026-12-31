import { lazy, Suspense } from "react";
import RoleFactor from "../factor/RoleFactor";
import { request, type Collection } from "../api";
import { useLoad } from "../load";
import { href } from "../router";
import { Heading, Loading, Pending } from "../ui";
import { listRoles } from "./api";
import { m } from "./messages";

const RoleForm = lazy(() => import("./RoleForm"));

// "+" is a new role.
export default function RoleScreen({ handle }: { handle: string }) {
  const load = useLoad(`role ${handle}`, () =>
    Promise.all([
      listRoles(),
      request<{ collections: Collection[] }>("GET", "/collections").then((b) => b.collections),
    ]),
  );
  const [roles, collections] = load.data ?? [];
  const role = roles?.find((r) => r.handle === handle);
  return (
    <>
      <a href={href.access("roles")}>{m("roles.back")}</a>
      <Heading>{handle === "+" ? m("roles.new") : (role?.name ?? m("roles.title"))}</Heading>
      {!collections ? (
        <Pending load={load} />
      ) : role?.unrestricted ? (
        <p>{m("roles.everything")}</p>
      ) : (
        <Suspense fallback={<Loading />}>
          <RoleForm role={role} collections={collections} />
        </Suspense>
      )}
      {/* Agents do not sign in. */}
      {role && !role.for_agents && <RoleFactor role={role} />}
    </>
  );
}
