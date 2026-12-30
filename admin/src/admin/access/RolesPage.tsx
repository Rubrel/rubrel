import { SiteSignIn } from "../password/SiteSignIn";
import RolesScreen from "./RolesScreen";
import Ungranted from "./Ungranted";

// The list of roles and what follows it: one chunk.
export default function RolesPage() {
  return (
    <>
      <RolesScreen />
      <Ungranted />
      <SiteSignIn />
    </>
  );
}
