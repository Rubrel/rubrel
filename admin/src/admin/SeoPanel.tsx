import { useState } from "react";
import seo from "../../../core/content/seo.schema.json";
import { localizeSchema } from "../i18n";
import AssistPanel from "./ai/AssistPanel";
import { fieldOf } from "./scalar";
import { SchemaControl } from "./SchemaControl";

// Spec: F-SEO-01, ADR-0051: what search engines and shared links show of an entry. The fields, their
// words and their limits are the core's JSON Schema, which the server validates with.

type Seo = Record<string, unknown>;

type Props = {
  collection: string;
  id: string;
  data: Record<string, unknown>;
  readOnly: string[];
  change: (patch: Record<string, unknown>) => void;
  leave: () => Promise<boolean>;
  onReload: () => void;
};

const schema = localizeSchema(seo);
const fields = Object.entries(schema.properties).map(([key, property]) => fieldOf(key, property));

export default function SeoPanel({ collection, id, data, readOnly, change, ...rest }: Props) {
  const [seo, setSeo] = useState<Seo>({ ...(data.seo as Seo | undefined) });
  // An empty value means the default, so it is not stored.
  const set = (key: string, value: unknown) => {
    const kept = Object.fromEntries(Object.entries(seo).filter(([name]) => name !== key));
    const next = value ? { ...kept, [key]: value } : kept;
    setSeo(next);
    change({ seo: next });
  };
  return (
    <>
      <details className="admin-fields">
        <summary>{schema.title}</summary>
        {fields.map((field) => (
          <SchemaControl
            key={field.key}
            field={field}
            initial={seo[field.key]}
            disabled={readOnly.includes("seo")}
            onValue={(value) => set(field.key, value)}
          />
        ))}
      </details>
      <AssistPanel {...rest} {...{ data, change }} target={`entries/${collection}/${id}`} />
    </>
  );
}
