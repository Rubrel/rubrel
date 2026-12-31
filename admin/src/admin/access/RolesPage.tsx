import { lazy } from "react";
import { may } from "../api";

const Roles = lazy(() => import("./RolesScreen"));
const Ungranted = lazy(() => import("./Ungranted"));
const SiteSignIn = lazy(() => import("../password/SiteSignIn"));

// The list of roles and what follows it, apart so that the router of the accounts stays small.
export default function RolesPage() {
  return (
    <>
      <Roles />
      <Ungranted />
      {may.settings && <SiteSignIn />}
    </>
  );
}
