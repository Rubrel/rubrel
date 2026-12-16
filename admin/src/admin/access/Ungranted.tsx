import { format } from "../../i18n";
import { request, type Collection } from "../api";
import { useLoad } from "../load";
import { listRoles } from "./api";
import { ungranted } from "./grants";

// Spec: F-USR-01, ADR-0053: a collection made before the default grants existed has none. Nothing
// grants them for the administrator, who may as well have meant it: the roles screen names them.

const en = {
  notice:
    "No role gives people access to these collections: {names}. Only technical administrators can use them. To grant access, open a role above.",
};

export default function Ungranted() {
  const load = useLoad("ungranted", () =>
    Promise.all([
      request<{ collections: Collection[] }>("GET", "/collections").then((b) => b.collections),
      listRoles(),
    ]),
  );
  const [collections = [], roles = []] = load.data ?? [];
  const names = ungranted(collections, roles).map((c) => c.name);
  // The region is there before its text, so that the text is announced.
  return (
    <p role="status" className="text-xs text-muted-foreground">
      {names.length > 0 && format(en.notice, { names: names.join(", ") })}
    </p>
  );
}
