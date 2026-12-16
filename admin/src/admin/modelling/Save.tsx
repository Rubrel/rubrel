import { useState } from "react";
import { ApiError, collectionPath, request, type Collection } from "../api";
import type { Model } from "../model";
import { Problems } from "../ui";
import type { Migration } from "./draft";
import { m } from "./messages";

// Spec: F-CONT-09, ADR-0050: a change is tried first. What it would lose is listed, and deleting it is
// a choice made for each field; only then is the change published.

type Refusal = { entry_id: string; slug: string; copy: string; field: string; reason: string };
type Impact = { rewritten: number; incomplete: number; refused: number; problems?: Refusal[] };

// "rows/0/room" is the field "rows.room".
const pathOf = (field: string) =>
  field
    .split("/")
    .filter((part) => !/^\d+$/.test(part))
    .join(".");

type Props = {
  collection: Collection;
  // The model and migrations of the draft as it is now.
  draft: () => { model: Model; migrations: Migration[] };
  onSaved: (collection: Collection) => void;
};

function useSave({ collection, draft, onSaved }: Props) {
  const [impact, setImpact] = useState<Impact>();
  const [drops, setDrops] = useState<string[]>([]);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const send = <T,>(dry_run: boolean) => {
    const { model, migrations } = draft();
    return request<T>("PUT", `${collectionPath(collection.handle)}/model`, {
      based_on: collection.schema_version,
      model,
      migrations: [...drops.map((field): Migration => ({ op: "drop", field })), ...migrations],
      dry_run,
    });
  };
  const run = async (action: () => Promise<void>) => {
    setBusy(true);
    setError(null);
    try {
      await action();
    } catch (failure) {
      setError(failure instanceof ApiError ? failure : new ApiError(0, String(failure)));
    }
    setBusy(false);
  };
  const publish = async () => {
    const saved = await send<{ collection: Collection }>(false);
    setImpact(undefined);
    setDrops([]);
    onSaved(saved.collection);
  };
  const check = () =>
    run(async () => {
      const tried = (await send<{ impact: Impact }>(true)).impact;
      if (tried.refused || tried.rewritten || tried.incomplete) setImpact(tried);
      else await publish();
    });
  const toggle = (field: string, on: boolean) =>
    setDrops((previous) => (on ? [...previous, field] : previous.filter((f) => f !== field)));
  return { impact, drops, error, busy, check, publish: () => run(publish), toggle };
}

function Refused({
  impact,
  drops,
  onDrop,
}: {
  impact: Impact;
  drops: string[];
  onDrop: (f: string, on: boolean) => void;
}) {
  const problems = impact.problems ?? [];
  const removed = [...new Set(problems.filter((p) => p.reason === "removed").map((p) => pathOf(p.field)))];
  return (
    <div role="alert" className="admin-problem">
      <p>{m("save.refused")}</p>
      <ul>
        {problems.map((p) => (
          <li key={`${p.entry_id}-${p.copy}-${p.field}`}>
            {m("save.problem", { entry: p.slug, copy: p.copy, field: p.field, reason: p.reason })}
          </li>
        ))}
      </ul>
      {[...new Set([...removed, ...drops])].map((field) => (
        <label key={field} className="admin-check">
          <input
            type="checkbox"
            checked={drops.includes(field)}
            onChange={(e) => onDrop(field, e.target.checked)}
          />
          {m("save.drop", { field })}
        </label>
      ))}
    </div>
  );
}

export function Save(props: Props) {
  const save = useSave(props);
  const { impact } = save;
  return (
    <>
      {impact && impact.refused > 0 && <Refused impact={impact} drops={save.drops} onDrop={save.toggle} />}
      {impact && !impact.refused && (
        <div role="status" className="admin-notice">
          {impact.rewritten > 0 && <p>{m("save.rewritten", { count: impact.rewritten })}</p>}
          {impact.incomplete > 0 && <p>{m("save.incomplete", { count: impact.incomplete })}</p>}
          <button
            type="button"
            className="admin-button admin-primary"
            disabled={save.busy}
            onClick={save.publish}
          >
            {m("save.publish")}
          </button>
        </div>
      )}
      <Problems error={save.error} />
      <button type="button" className="admin-button admin-primary" disabled={save.busy} onClick={save.check}>
        {m("save.check")}
      </button>
    </>
  );
}
