import { useState, type FormEvent } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { dateTime } from "../access/api";
import { useAction } from "../access/Reauth";
import { RowButton } from "../access/RowButton";
import { Pending, TextField } from "../ui";
import { m, reason, type AgentKey } from "./messages";

// Spec: F-SEO-03, ADR 0085: the policy of each agent, and the visits of the agents.

type Policy = "allow" | "limit" | "block";
type Rule = {
  id: string;
  name: string;
  origin: string;
  token: string;
  policy: Policy;
  rate: number;
};
type Settings = {
  default_policy: Policy;
  default_rate: number;
  retention_days: number;
};
type Row = {
  agent: string;
  class: string;
  decision: string;
  reason: string;
  requests: number;
  last_seen: string;
};
type Overview = {
  agents: Rule[];
  settings: Settings;
  traffic: Row[];
  checking: boolean;
  days: number;
};

const base = "/admin/agent-traffic";
const BLANK: Rule = {
  id: "",
  name: "",
  origin: "",
  token: "",
  policy: "block",
  rate: 60,
};

function PolicyChoice(props: { value: Policy; onChange: (p: Policy) => void; label: string }) {
  return (
    <label className="admin-field">
      {props.label}
      <select
        className="admin-input"
        value={props.value}
        onChange={(e) => props.onChange(e.target.value as Policy)}
      >
        {(["allow", "limit", "block"] as const).map((p) => (
          <option key={p} value={p}>
            {m(`agents.policy.${p}`)}
          </option>
        ))}
      </select>
    </label>
  );
}

function RuleForm(props: { rule: Rule; onDone: () => void }) {
  const [rule, setRule] = useState(props.rule);
  const action = useAction();
  const set = (change: Partial<Rule>) => setRule((r) => ({ ...r, ...change }));
  const submit = (event: FormEvent) => {
    event.preventDefault();
    action.run(async () => {
      const { id, ...body } = rule;
      await request(
        id ? "PUT" : "POST",
        id ? `${base}/agents/${encodeURIComponent(id)}` : `${base}/agents`,
        body,
      );
      props.onDone();
    });
  };
  return (
    <form onSubmit={submit} className="admin-form" aria-labelledby="agent-form">
      <h3 id="agent-form">{rule.id ? m("agents.edit") : m("agents.add")}</h3>
      <TextField
        label={m("agents.field.name")}
        required
        maxLength={100}
        value={rule.name}
        onValue={(name) => set({ name })}
      />
      <TextField
        label={m("agents.field.origin")}
        help={m("agents.field.origin.help")}
        type="url"
        value={rule.origin}
        onValue={(origin) => set({ origin })}
      />
      <TextField
        label={m("agents.field.token")}
        help={m("agents.field.token.help")}
        maxLength={64}
        value={rule.token}
        onValue={(token) => set({ token })}
      />
      <PolicyChoice
        label={m("agents.field.policy")}
        value={rule.policy}
        onChange={(policy) => set({ policy })}
      />
      {rule.policy === "limit" && (
        <TextField
          label={m("agents.field.rate")}
          type="number"
          min={1}
          max={6000}
          required
          value={String(rule.rate)}
          onValue={(rate) => set({ rate: Number(rate) })}
        />
      )}
      {action.feedback}
      <div className="admin-actions">
        <button type="submit" className="admin-button admin-primary" disabled={action.busy}>
          {m("agents.save")}
        </button>
        <button type="button" className="admin-button" onClick={props.onDone}>
          {m("agents.cancel")}
        </button>
      </div>
    </form>
  );
}

function Defaults({ initial }: { initial: Settings }) {
  const [s, setS] = useState(initial);
  const [saved, setSaved] = useState(false);
  const action = useAction();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setSaved(false);
    action.run(async () => {
      await request("PUT", `${base}/settings`, s);
      setSaved(true);
    });
  };
  return (
    <form onSubmit={submit} className="admin-form" aria-labelledby="agent-defaults">
      <h3 id="agent-defaults">{m("agents.defaults")}</h3>
      <PolicyChoice
        label={m("agents.defaults.policy")}
        value={s.default_policy}
        onChange={(default_policy) => setS({ ...s, default_policy })}
      />
      {s.default_policy === "limit" && (
        <TextField
          label={m("agents.defaults.rate")}
          type="number"
          min={1}
          max={6000}
          value={String(s.default_rate)}
          onValue={(v) => setS({ ...s, default_rate: Number(v) })}
        />
      )}
      <TextField
        label={m("agents.defaults.retention")}
        help={m("agents.defaults.retention.help")}
        type="number"
        min={1}
        max={365}
        value={String(s.retention_days)}
        onValue={(v) => setS({ ...s, retention_days: Number(v) })}
      />
      {action.feedback}
      <button type="submit" className="admin-button" disabled={action.busy}>
        {m("agents.defaults.save")}
      </button>
      <p role="status">{saved && m("agents.defaults.saved")}</p>
    </form>
  );
}

type Line = {
  agent: string;
  class: string;
  served: number;
  throttled: number;
  blocked: number;
  seen: string;
  why: Set<string>;
};

// One line for each agent and kind: what the server counted by outcome and reason, summed.
function lines(rows: Row[]): Line[] {
  const byKey = new Map<string, Line>();
  for (const r of rows) {
    const key = `${r.class}\n${r.agent}`;
    const line = byKey.get(key) ?? {
      agent: r.agent,
      class: r.class,
      served: 0,
      throttled: 0,
      blocked: 0,
      seen: "",
      why: new Set(),
    };
    line[r.decision as "served" | "throttled" | "blocked"] += r.requests;
    if (r.last_seen > line.seen) line.seen = r.last_seen;
    if (r.class === "claimed" && r.reason) line.why.add(reason(r.reason));
    byKey.set(key, line);
  }
  return [...byKey.values()].sort((a, b) => a.class.localeCompare(b.class) || a.agent.localeCompare(b.agent));
}

function Visits(props: { rows: Row[]; rules: Rule[]; onSet: (agent: string) => void }) {
  const all = lines(props.rows);
  if (all.length === 0) return <p className="admin-empty">{m("agents.visits.empty")}</p>;
  const name = (l: Line) => l.agent || m(l.class === "human" ? "agents.class.human" : "agents.unnamed");
  return (
    <div className="admin-table-scroll" tabIndex={0} role="group" aria-label={m("agents.visits")}>
      <table className="admin-table">
        <thead>
          <tr>
            {(["agent", "class", "served", "throttled", "blocked", "seen", "why"] as const).map((c) => (
              <th key={c} scope="col">
                {m(`agents.${c}`)}
              </th>
            ))}
            <th scope="col">
              <span className="admin-hidden">{m("agents.actions")}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {all.map((l) => (
            <tr key={`${l.class} ${l.agent}`}>
              <th scope="row">{name(l) === "other" ? m("agents.other") : name(l)}</th>
              <td>{m(`agents.class.${l.class}` as AgentKey)}</td>
              <td>{l.served}</td>
              <td>{l.throttled}</td>
              <td>{l.blocked}</td>
              <td>{dateTime(l.seen)}</td>
              <td>{[...l.why].join(", ")}</td>
              <td>
                {l.class !== "human" &&
                  l.agent &&
                  !props.rules.some((r) => r.origin === l.agent || r.token === l.agent) && (
                    <RowButton
                      text={m("agents.set")}
                      label={m("agents.set.label", { name: l.agent })}
                      onClick={() => props.onSet(l.agent)}
                    />
                  )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export default function AgentTraffic() {
  const [days, setDays] = useState(7);
  const load = useLoad(`agent traffic ${days}`, () => request<Overview>("GET", `${base}?days=${days}`));
  const [editing, setEditing] = useState<Rule | null>(null);
  const action = useAction();
  const data = load.data;
  const done = () => {
    setEditing(null);
    load.reload();
  };
  const remove = (r: Rule) => {
    if (!window.confirm(m("agents.delete.confirm", { name: r.name }))) return;
    action.run(async () => {
      await request("DELETE", `${base}/agents/${encodeURIComponent(r.id)}`);
      load.reload();
    });
  };
  return (
    <section className="admin-section" aria-labelledby="agent-traffic">
      <h2 id="agent-traffic">{m("agents.title")}</h2>
      <p className="admin-help">{m("agents.intro")}</p>
      {!data ? (
        <Pending load={load} />
      ) : (
        <>
          {!data.checking && <p role="status">{m("agents.unchecked")}</p>}
          <label className="admin-field">
            {m("agents.period")}
            <select className="admin-input" value={days} onChange={(e) => setDays(Number(e.target.value))}>
              {[1, 7, 30, 90].map((d) => (
                <option key={d} value={d}>
                  {m(`agents.period.${d}` as AgentKey)}
                </option>
              ))}
            </select>
          </label>
          <h3>{m("agents.visits")}</h3>
          <Visits
            rows={data.traffic}
            rules={data.agents}
            onSet={(agent) =>
              setEditing({
                ...BLANK,
                name: agent,
                [agent.startsWith("https://") ? "origin" : "token"]: agent,
              })
            }
          />
          <h3>{m("agents.rules")}</h3>
          <p className="admin-help">{m("agents.rules.help")}</p>
          {data.agents.length === 0 ? (
            <p className="admin-empty">{m("agents.rules.empty")}</p>
          ) : (
            <div className="admin-table-scroll" tabIndex={0} role="group" aria-label={m("agents.rules")}>
              <table className="admin-table">
                <thead>
                  <tr>
                    <th scope="col">{m("agents.name")}</th>
                    <th scope="col">{m("agents.matches")}</th>
                    <th scope="col">{m("agents.policy")}</th>
                    <th scope="col">
                      <span className="admin-hidden">{m("agents.actions")}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {data.agents.map((r) => (
                    <tr key={r.id}>
                      <th scope="row">{r.name}</th>
                      <td>
                        <span className="admin-data">{[r.origin, r.token].filter(Boolean).join(" ")}</span>
                      </td>
                      <td>
                        {r.policy === "limit"
                          ? m("agents.policy.limit.rate", { n: r.rate })
                          : m(`agents.policy.${r.policy}`)}
                      </td>
                      <td>
                        <div className="admin-actions">
                          <RowButton
                            text={m("agents.change")}
                            label={m("agents.change.label", { name: r.name })}
                            onClick={() => setEditing(r)}
                          />
                          <RowButton
                            text={m("agents.delete")}
                            label={m("agents.delete.label", { name: r.name })}
                            onClick={() => remove(r)}
                          />
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {action.feedback}
          {editing ? (
            <RuleForm key={editing.id || editing.name} rule={editing} onDone={done} />
          ) : (
            <button type="button" className="admin-button" onClick={() => setEditing(BLANK)}>
              {m("agents.add")}
            </button>
          )}
          <Defaults initial={data.settings} />
        </>
      )}
    </section>
  );
}
