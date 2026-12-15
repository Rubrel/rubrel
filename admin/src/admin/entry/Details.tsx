import { lazy, Suspense, useState } from "react";
import type { Draft } from "../entry-session";
import { m } from "../messages";
import type { EntryShape } from "../model";
import { TextField } from "../ui";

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
  initial: Draft;
  readOnly: string[];
  change: (patch: Draft["data"], slug?: string) => void;
};

export default function Details({ shape, entry, initial, readOnly, change }: Props) {
  const [slug, setSlug] = useState(initial.slug);
  return (
    <>
      <details className="admin-fields" open={!shape.document}>
        <summary>{m("editor.details")}</summary>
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
        {shape.fields.length > 0 && (
          <Suspense fallback={<p role="status">{m("session.loading")}</p>}>
            <EntryFields
              collection={entry.collection}
              fields={shape.fields}
              initial={initial.data}
              readOnly={readOnly}
              onValue={(key, value) => change({ [key]: value })}
            />
          </Suspense>
        )}
        <Suspense fallback={null}>
          <UsedIn {...entry} />
        </Suspense>
      </details>
      <Suspense fallback={null}>
        <EntryTools {...entry} templates={!shape.single} />
      </Suspense>
      {shape.seo && (
        <Suspense>
          <SeoPanel
            initial={initial.data.seo}
            disabled={readOnly.includes("seo")}
            onChange={(seo) => change({ seo })}
          />
        </Suspense>
      )}
    </>
  );
}
