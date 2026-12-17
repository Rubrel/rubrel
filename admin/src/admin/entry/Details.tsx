import { lazy, Suspense, useState } from "react";
import type { Draft } from "../entry-session";
import { FieldProblems } from "./problems";
import { TranslationsSlot } from "../languages/slot";
import { m } from "../messages";
import type { EntryShape } from "../model";
import { Loading, TextField } from "../ui";

// The slug and the fields that are neither the title nor the document, fetched with the entry.

// The fields drawn from the content model, where the entry is used, and how it is found are chunks of
// their own.
const EntryFields = lazy(() => import("./EntryFields"));
const UsedIn = lazy(() => import("./UsedIn"));
const SeoPanel = lazy(() => import("../SeoPanel"));
const EntryTools = lazy(() => import("./EntryTools"));

type Props = {
  shape: EntryShape;
  entry: { collection: string; id: string };
  // The draft as it stands when this mounts: the sidebar's tab comes and goes while the entry is edited.
  read: () => Draft;
  // Fields the server refused, by key, with what it said.
  problems?: Record<string, string>;
  // In the editor's sidebar, where the sections open and the problems of what has no field are listed.
  panel?: boolean;
  readOnly: string[];
  change: (patch: Draft["data"], slug?: string) => void;
  translations: { canCreate: boolean; leave: () => Promise<boolean> };
};

// What the server refused where no field of this list shows it: the slug, the search and sharing.
function Unplaced({ shape, problems }: { shape: EntryShape; problems: Record<string, string> }) {
  const keys = new Set(shape.fields.map((field) => field.key));
  const rest = Object.entries(problems).filter(([key]) => !keys.has(key));
  if (rest.length === 0) return null;
  return (
    <ul role="alert" className="admin-field-problem">
      {rest.map(([key, detail]) => (
        <li key={key}>
          {key}: {detail}
        </li>
      ))}
    </ul>
  );
}

export default function Details({
  shape,
  entry,
  read,
  problems = {},
  panel,
  readOnly,
  change,
  translations,
}: Props) {
  const [initial] = useState(read);
  const [slug, setSlug] = useState(initial.slug);
  const content = (
    <>
      {!shape.single && (
        <TextField
          label={m("common.slug")}
          help={m("common.slug.help")}
          value={slug}
          onValue={(value) => {
            setSlug(value);
            change({}, value);
          }}
        />
      )}
      <Suspense fallback={<Loading />}>
        {shape.fields.length > 0 && (
          <EntryFields
            collection={entry.collection}
            fields={shape.fields}
            initial={initial.data}
            readOnly={readOnly}
            onValue={(key, value) => change({ [key]: value })}
          />
        )}
        <UsedIn {...entry} />
      </Suspense>
    </>
  );
  return (
    <FieldProblems value={problems}>
      {panel && <Unplaced shape={shape} problems={problems} />}
      <TranslationsSlot {...entry} {...translations} fields={shape.fields} />
      {panel ? (
        <section className="admin-fields" aria-labelledby="entry-fields-title">
          <h3 id="entry-fields-title" className="admin-fields-title">
            {m("editor.details")}
          </h3>
          {content}
        </section>
      ) : (
        <details className="admin-fields" open>
          <summary>{m("editor.details")}</summary>
          {content}
        </details>
      )}
      <Suspense>
        <EntryTools {...entry} lock={!panel} templates={!shape.single} />
        {shape.seo && (
          <SeoPanel
            initial={initial.data.seo}
            disabled={readOnly.includes("seo")}
            onChange={(seo) => change({ seo })}
          />
        )}
      </Suspense>
    </FieldProblems>
  );
}
