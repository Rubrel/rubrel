import { useState } from "react";
import { href } from "../router";
import { Pending } from "../ui";
import { m } from "./entry-messages";
import { countOf, useUsage, type Usage } from "./usage";

// Spec: F-CONT-08: the entries that point to one, in its detail view and before it is deleted.

export function Referrers({ usage }: { usage: Usage }) {
  return (
    <>
      <ul>
        {usage.entries.map((used) => (
          <li key={used.id}>
            <a href={href.entry(used.collection, used.id)}>{used.title || used.slug}</a>
          </li>
        ))}
      </ul>
      {usage.others > 0 && <p>{m("used.others", { count: usage.others })}</p>}
    </>
  );
}

function Usages({ collection, id }: { collection: string; id: string }) {
  const load = useUsage(collection, id);
  if (!load.data) return <Pending load={load} />;
  const count = countOf(load.data);
  return (
    <>
      <p>{count > 0 ? m("used.count", { count }) : m("used.none")}</p>
      <Referrers usage={load.data} />
    </>
  );
}

// Asked only once opened.
export default function UsedIn(props: { collection: string; id: string }) {
  const [open, setOpen] = useState(false);
  return (
    <details onToggle={(event) => setOpen(event.currentTarget.open)}>
      <summary>{m("used.title")}</summary>
      {open && <Usages {...props} />}
    </details>
  );
}
