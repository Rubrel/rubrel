import { Button } from "@/components/ui/button";
import { useState } from "react";
import type { Entry } from "./api";
import { Comparison } from "./Comparison";
import type { EntrySession } from "./entry-session";
import { changesBetween } from "./revision-text";
import { Problems } from "./ui";
import { w } from "./workflow-messages";
import "./workflow.css";

// Spec: F-EDIT-04: someone else saved. The text stays on screen until the person has chosen.

type Props = { session: EntrySession; theirs: Entry; onReload: () => void };

export default function ConflictNotice({ session, theirs, onReload }: Props) {
  const [compare, setCompare] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const run = (work: Promise<unknown>) => {
    setError(null);
    work.catch(setError);
  };
  return (
    <section role="alert" className="admin-conflict" aria-labelledby="admin-conflict">
      <h2 id="admin-conflict">{w("conflict.title")}</h2>
      <p>{w("conflict.body")}</p>
      <div className="admin-workflow-actions">
        <Button
          variant="outline"
          type="button"

          aria-expanded={compare}
          onClick={() => setCompare(!compare)}
        >
          {w("conflict.compare")}
        </Button>
        <Button
          variant="outline"
          type="button"

          aria-describedby="admin-mine"
          onClick={() => run(session.keepMine())}
        >
          {w("conflict.mine")}
        </Button>
        <Button
          variant="outline"
          type="button"

          aria-describedby="admin-theirs"
          onClick={() => run(session.setMineAside().then(onReload))}
        >
          {w("conflict.theirs")}
        </Button>
      </div>
      <p id="admin-mine" className="text-xs text-muted-foreground">
        {w("conflict.mineHelp")}
      </p>
      <p id="admin-theirs" className="text-xs text-muted-foreground">
        {w("conflict.theirsHelp")}
      </p>
      {compare && (
        <Comparison
          changes={changesBetween(session.autosave.value().data, theirs.data ?? {})}
          from={w("conflict.yours")}
          to={w("conflict.other")}
        />
      )}
      <Problems error={error} />
    </section>
  );
}
