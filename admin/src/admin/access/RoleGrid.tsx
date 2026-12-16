import { TableCard } from "../ui";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import {
  Table,
  TableCaption,
  TableHeader,
  TableRow,
  TableHead,
  TableBody,
  TableCell,
} from "@/components/ui/table";
import { Label } from "@/components/ui/label";
import type { Collection } from "../api";
import { m, type AccessKey } from "./messages";
import { allowedToAgents, hasOwn, RESOURCES, ENTRY_ACTIONS, setIn, type Action } from "./grants";
import type { Rules, Scopes } from "./grants";

type Row = { resource: string; name: string; actions: readonly Action[] };

function ScopeSelect(props: {
  label: string;
  own: boolean;
  value: string;
  onValue: (value: string) => void;
}) {
  return (
    <NativeSelect
      className="w-full min-w-24"
      aria-label={props.label}
      value={props.value}
      onChange={(e) => props.onValue(e.target.value)}
    >
      <NativeSelectOption value="">{m("roles.none")}</NativeSelectOption>
      {props.own && <NativeSelectOption value="own">{m("roles.own")}</NativeSelectOption>}
      <NativeSelectOption value="all">{m(props.own ? "roles.all" : "roles.yes")}</NativeSelectOption>
    </NativeSelect>
  );
}

// One row per resource or collection, one column per action.
function Grid(props: {
  title: string;
  rows: Row[];
  forAgents: boolean;
  scopes: Scopes;
  onScopes: (scopes: Scopes) => void;
}) {
  const columns = [...new Set(props.rows.flatMap((r) => r.actions))].filter((a) =>
    props.rows.some((r) => !props.forAgents || allowedToAgents(r.resource, a)),
  );
  return (
    <TableCard tabIndex={0} role="group" aria-label={props.title}>
      <Table>
        <TableCaption>{props.title}</TableCaption>
        <TableHeader>
          <TableRow>
            <TableHead scope="col">{m("roles.resource")}</TableHead>
            {columns.map((a) => (
              <TableHead key={a} scope="col">
                {m(`action.${a}`)}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {props.rows.map((row) => (
            <TableRow key={row.resource}>
              <TableHead scope="row">{row.name}</TableHead>
              {columns.map((a) => {
                const permission = `${row.resource}.${a}`;
                const offered =
                  row.actions.includes(a) && (!props.forAgents || allowedToAgents(row.resource, a));
                return (
                  <TableCell key={a}>
                    {offered && (
                      <ScopeSelect
                        label={`${row.name}: ${m(`action.${a}`)}`}
                        own={hasOwn(row.resource, a)}
                        value={props.scopes[permission] ?? ""}
                        onValue={(v) => props.onScopes(setIn(props.scopes, permission, v))}
                      />
                    )}
                  </TableCell>
                );
              })}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableCard>
  );
}

const fieldsOf = (c: Collection) => {
  const schema = c.schema as { properties?: Record<string, { title?: string }> } | undefined;
  return Object.entries(schema?.properties ?? {});
};

function FieldRules(props: { collections: Collection[]; rules: Rules; onRules: (rules: Rules) => void }) {
  return (
    <>
      <p className="text-xs text-muted-foreground">{m("roles.fields.help")}</p>
      {props.collections.map((c) => (
        <fieldset key={c.handle} className="admin-choices">
          <legend>
            {m("roles.fields")}: {c.name}
          </legend>
          {fieldsOf(c).map(([field, schema]) => {
            const key = `${c.handle}/${field}`;
            return (
              <Label key={field} className="flex flex-col gap-1.5">
                {schema.title ?? field}
                <NativeSelect
                  className="w-full min-w-24"
                  aria-label={`${c.name}: ${schema.title ?? field}`}
                  value={props.rules[key] ?? ""}
                  onChange={(e) => props.onRules(setIn(props.rules, key, e.target.value))}
                >
                  <NativeSelectOption value="">{m("roles.field.follows")}</NativeSelectOption>
                  <NativeSelectOption value="read_only">{m("roles.field.read_only")}</NativeSelectOption>
                  <NativeSelectOption value="hidden">{m("roles.field.hidden")}</NativeSelectOption>
                </NativeSelect>
              </Label>
            );
          })}
        </fieldset>
      ))}
    </>
  );
}

export function Permissions(props: {
  collections: Collection[];
  forAgents: boolean;
  scopes: Scopes;
  onScopes: (scopes: Scopes) => void;
  rules: Rules;
  onRules: (rules: Rules) => void;
}) {
  const entries = props.collections.map((c) => ({
    resource: `entries:${c.handle}`,
    name: c.name,
    actions: ENTRY_ACTIONS,
  }));
  const general = RESOURCES.map((r) => ({
    resource: r.name,
    name: m(`resource.${r.name}` as AccessKey),
    actions: r.actions as readonly Action[],
  })).filter((r) => !props.forAgents || r.actions.some((a) => allowedToAgents(r.resource, a)));
  return (
    <>
      {entries.length > 0 && <Grid {...props} title={m("roles.entries")} rows={entries} />}
      <Grid {...props} title={m("roles.general")} rows={general} />
      <FieldRules collections={props.collections} rules={props.rules} onRules={props.onRules} />
    </>
  );
}
