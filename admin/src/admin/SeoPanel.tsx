import { useState } from "react";
import schema from "../../../core/content/seo.schema.json";
import { SchemaControl } from "./SchemaControl";
import { fieldOf } from "./schema";

// Spec: F-SEO-01, ADR-0051: what search engines and shared links show of an entry. The fields, their
// words and their limits are the core's JSON Schema, which the server validates with.

type Seo = Record<string, unknown>;

type Props = { initial: unknown; disabled: boolean; onChange: (seo: Seo) => void };

const fields = Object.entries(schema.properties).map(([key, property]) => fieldOf(key, property));

export default function SeoPanel({ initial, disabled, onChange }: Props) {
  const [seo, setSeo] = useState<Seo>({ ...(initial as Seo | undefined) });
  // An empty value means the default, so it is not stored.
  const set = (key: string, value: unknown) => {
    const rest = Object.fromEntries(Object.entries(seo).filter(([name]) => name !== key));
    const next = value ? { ...rest, [key]: value } : rest;
    setSeo(next);
    onChange(next);
  };
  return (
    <details className="admin-fields">
      <summary>{schema.title}</summary>
      {fields.map((field) => (
        <SchemaControl
          key={field.key}
          field={field}
          initial={seo[field.key]}
          disabled={disabled}
          onValue={(value) => set(field.key, value)}
        />
      ))}
    </details>
  );
}
