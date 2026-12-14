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
    <select
      className="admin-input"
      aria-label={props.label}
      value={props.value}
      onChange={(e) => props.onValue(e.target.value)}
    >
      <option value="">{m("roles.none")}</option>
      {props.own && <option value="own">{m("roles.own")}</option>}
      <option value="all">{m(props.own ? "roles.all" : "roles.yes")}</option>
    </select>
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
    <div className="admin-table-scroll" tabIndex={0} role="group" aria-label={props.title}>
      <table className="admin-table">
        <caption>{props.title}</caption>
        <thead>
          <tr>
            <th scope="col">{m("roles.resource")}</th>
            {columns.map((a) => (
              <th key={a} scope="col">
                {m(`action.${a}`)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {props.rows.map((row) => (
            <tr key={row.resource}>
              <th scope="row">{row.name}</th>
              {columns.map((a) => {
                const permission = `${row.resource}.${a}`;
                const offered =
                  row.actions.includes(a) && (!props.forAgents || allowedToAgents(row.resource, a));
                return (
                  <td key={a}>
                    {offered && (
                      <ScopeSelect
                        label={`${row.name}: ${m(`action.${a}`)}`}
                        own={hasOwn(row.resource, a)}
                        value={props.scopes[permission] ?? ""}
                        onValue={(v) => props.onScopes(setIn(props.scopes, permission, v))}
                      />
                    )}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const fieldsOf = (c: Collection) => {
  const schema = c.schema as { properties?: Record<string, { title?: string }> } | undefined;
  return Object.entries(schema?.properties ?? {});
};

function FieldRules(props: { collections: Collection[]; rules: Rules; onRules: (rules: Rules) => void }) {
  return (
    <>
      <p className="admin-help">{m("roles.fields.help")}</p>
      {props.collections.map((c) => (
        <fieldset key={c.handle} className="admin-choices">
          <legend>
            {m("roles.fields")}: {c.name}
          </legend>
          {fieldsOf(c).map(([field, schema]) => {
            const key = `${c.handle}/${field}`;
            return (
              <label key={field} className="admin-field">
                {schema.title ?? field}
                <select
                  className="admin-input"
                  aria-label={`${c.name}: ${schema.title ?? field}`}
                  value={props.rules[key] ?? ""}
                  onChange={(e) => props.onRules(setIn(props.rules, key, e.target.value))}
                >
                  <option value="">{m("roles.field.follows")}</option>
                  <option value="read_only">{m("roles.field.read_only")}</option>
                  <option value="hidden">{m("roles.field.hidden")}</option>
                </select>
              </label>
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
