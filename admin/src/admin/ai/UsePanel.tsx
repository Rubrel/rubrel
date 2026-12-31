import { useState, type FormEvent, type ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { NativeSelect } from "@/components/ui/native-select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { dateTime } from "../access/api";
import { useAction } from "../access/Reauth";
import { RowButton } from "../access/RoleChoices";
import { request } from "../api";
import { useLoad } from "../load";
import { EmptyState, Labelled, Pending, TableCard, TextField } from "../ui";
import { count, modelsInUse, money, numberOf, OFF, textOf, total } from "./use";
import type { Job, Profile, Settings, Task, Use } from "./use";
import { u, type UseWord } from "./use-words";

// Spec: F-IA-01, F-IA-04, ADR 0098: who does each task, the monthly limits, what was used and the jobs.

type Named = { id: string; name: string; model: string };

const taskName = (name: string) => u(`task.${name}` as UseWord);

function NumberField(props: {
  label: string;
  help?: string;
  value: number | null;
  onValue: (value: number | null) => void;
  step?: string;
}) {
  const { value, onValue, step = "1", ...rest } = props;
  return (
    <TextField
      {...rest}
      type="number"
      min={0}
      step={step}
      value={textOf(value)}
      onValue={(text) => onValue(numberOf(text))}
    />
  );
}

function Part({ title, help, children }: { title: string; help?: string; children: ReactNode }) {
  return (
    <section className="flex w-full flex-col items-start gap-4" aria-label={title}>
      <h2 className="text-base font-semibold">{title}</h2>
      {help && <p className="text-sm text-muted-foreground">{help}</p>}
      {children}
    </section>
  );
}

function TaskFields(props: {
  task: Task;
  profile: Profile;
  providers: Named[];
  onChange: (profile: Profile) => void;
}) {
  const { task, profile, onChange } = props;
  const set = (change: Partial<Profile>) => onChange({ ...profile, ...change });
  return (
    <div className="flex w-full flex-col gap-3">
      <Labelled
        label={taskName(task.name)}
        help={task.classes.map((name) => u(`task.sends.${name}` as UseWord)).join(" ")}
      >
        {(control) => (
          <NativeSelect
            {...control}
            value={profile.provider}
            onChange={(event) => set({ provider: event.target.value })}
          >
            <option value="">{u("task.off")}</option>
            {props.providers.map((provider) => (
              <option key={provider.id} value={provider.id}>
                {provider.name}
              </option>
            ))}
          </NativeSelect>
        )}
      </Labelled>
      {profile.provider && (
        <details>
          <summary aria-label={u("options.label", { task: taskName(task.name) })}>{u("options")}</summary>
          <div className="flex flex-col gap-4 py-3">
            <TextField
              label={u("model")}
              help={u("model.help")}
              maxLength={200}
              spellCheck={false}
              value={profile.model}
              onValue={(model) => set({ model })}
            />
            <NumberField
              label={u("length")}
              help={u("length.help", { count: count(task.max_tokens) })}
              value={profile.max_tokens || null}
              onValue={(value) => set({ max_tokens: value ?? 0 })}
            />
            <NumberField
              label={u("temperature")}
              help={u("temperature.help")}
              step="0.1"
              value={profile.temperature}
              onValue={(temperature) => set({ temperature })}
            />
            <Labelled label={u("effort")}>
              {(control) => (
                <NativeSelect
                  {...control}
                  value={profile.effort}
                  onChange={(event) => set({ effort: event.target.value })}
                >
                  {["", "low", "medium", "high"].map((level) => (
                    <option key={level} value={level}>
                      {u(`effort.${level || "none"}` as UseWord)}
                    </option>
                  ))}
                </NativeSelect>
              )}
            </Labelled>
            <NumberField
              label={u("limit.task")}
              value={profile.limit.tokens}
              onValue={(tokens) => set({ limit: { ...profile.limit, tokens } })}
            />
          </div>
        </details>
      )}
    </div>
  );
}

function SettingsForm({ use, providers, onSaved }: { use: Use; providers: Named[]; onSaved: () => void }) {
  const [form, setForm] = useState(use.settings);
  const action = useAction();
  const set = (change: Partial<Settings>) => setForm((all) => ({ ...all, ...change }));
  const price = (model: string) => form.prices[model] ?? { input: null, output: null };
  const setPrice = (model: string, side: "input" | "output", value: number | null) =>
    set({
      prices: { ...form.prices, [model]: { ...price(model), [side]: value } as Settings["prices"][string] },
    });
  const submit = (event: FormEvent) => {
    event.preventDefault();
    // A model without its two prices has no known price: it is left out, not counted as free.
    const prices = Object.fromEntries(
      Object.entries(form.prices).filter(([, p]) => Number.isFinite(p.input) && Number.isFinite(p.output)),
    );
    const body = { settings: { ...form, prices }, version: use.version };
    action.run(() => request("PUT", "/admin/ai/settings", body).then(onSaved));
  };
  return (
    <form
      onSubmit={submit}
      aria-label={u("tasks")}
      className="flex w-full max-w-md flex-col items-start gap-6"
    >
      <Part title={u("tasks")} help={u("tasks.help")}>
        {use.tasks.map((task) => (
          <TaskFields
            key={task.name}
            task={task}
            profile={form.tasks[task.name] ?? OFF}
            providers={providers}
            onChange={(profile) => set({ tasks: { ...form.tasks, [task.name]: profile } })}
          />
        ))}
      </Part>
      <Part title={u("limits")} help={u("limits.help")}>
        <NumberField
          label={u("limit.tokens")}
          value={form.limit.tokens}
          onValue={(tokens) => set({ limit: { ...form.limit, tokens } })}
        />
        <NumberField
          label={u("limit.amount")}
          step="any"
          value={form.limit.amount}
          onValue={(amount) => set({ limit: { ...form.limit, amount } })}
        />
        <TextField
          label={u("currency")}
          help={u("currency.help")}
          required
          pattern="[A-Z]{3}"
          maxLength={3}
          value={form.currency}
          onValue={(currency) => set({ currency: currency.toUpperCase() })}
        />
      </Part>
      {modelsInUse(form, providers).length > 0 && (
        <Part title={u("prices")} help={u("prices.help")}>
          {modelsInUse(form, providers).map((model) =>
            (["input", "output"] as const).map((side) => (
              <NumberField
                key={`${model} ${side}`}
                label={u(`price.${side}`, { model })}
                step="any"
                value={price(model)[side]}
                onValue={(value) => setPrice(model, side, value)}
              />
            )),
          )}
        </Part>
      )}
      {action.feedback}
      <Button type="submit" disabled={action.busy}>
        {u("save")}
      </Button>
    </form>
  );
}

function Rows({ label, heads, children }: { label: string; heads: UseWord[]; children: ReactNode }) {
  return (
    <TableCard tabIndex={0} role="group" aria-label={label}>
      <Table>
        <TableHeader>
          <TableRow>
            {heads.map((head) => (
              <TableHead key={head} scope="col">
                {u(head)}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>{children}</TableBody>
      </Table>
    </TableCard>
  );
}

function UseTable({ use }: { use: Use }) {
  if (use.use.length === 0) return <EmptyState>{u("use.empty")}</EmptyState>;
  const sum = total(use.use);
  const row = (name: string, calls: number, tokens: number, cost: number) => (
    <TableRow key={name}>
      <TableHead scope="row">{name}</TableHead>
      <TableCell>{count(calls)}</TableCell>
      <TableCell>{count(tokens)}</TableCell>
      <TableCell>{money(cost, use.settings.currency)}</TableCell>
    </TableRow>
  );
  return (
    <Rows label={u("use")} heads={["use.task", "use.calls", "use.tokens", "use.cost"]}>
      {use.use.map((one) =>
        row(taskName(one.task), one.calls, one.input_tokens + one.output_tokens, one.cost_micros),
      )}
      {row(u("use.total"), sum.calls, sum.tokens, sum.cost)}
    </Rows>
  );
}

function JobTable({ jobs, onCancel }: { jobs: Job[]; onCancel: (job: Job) => void }) {
  if (jobs.length === 0) return <EmptyState>{u("jobs.empty")}</EmptyState>;
  return (
    <Rows label={u("jobs")} heads={["use.task", "job.about", "job.status", "job.when", "job.actions"]}>
      {jobs.map((job) => (
        <TableRow key={job.id}>
          <TableHead scope="row">{taskName(job.task)}</TableHead>
          <TableCell>{job.target}</TableCell>
          <TableCell className="whitespace-normal">
            {u(`job.${job.status}` as UseWord)}
            {job.reason && <span className="block text-muted-foreground">{job.reason}</span>}
          </TableCell>
          <TableCell>{dateTime(job.created_at)}</TableCell>
          <TableCell>
            {(job.status === "queued" || job.status === "running") && (
              <RowButton
                text={u("job.cancel")}
                label={u("job.cancel.label", { task: taskName(job.task), target: job.target })}
                onClick={() => onCancel(job)}
              />
            )}
          </TableCell>
        </TableRow>
      ))}
    </Rows>
  );
}

type SiteSettings = Record<string, unknown>;
const siteSettings = () => request<SiteSettings>("GET", "/seo/settings");

// Whether public pages tell what AI wrote (ADR 0099): one of the site's settings, saved when it is ticked.
function MarksPart() {
  const { data, set } = useLoad("ai marks", siteSettings);
  const action = useAction();
  if (!data) return null;
  const save = (shown: boolean) =>
    action.run(async () => {
      const now = await siteSettings();
      set(await request<SiteSettings>("PUT", "/seo/settings", { ...now, hide_ai_marks: !shown }));
    });
  return (
    <Part title={u("marks")} help={u("marks.help")}>
      <Label>
        <Checkbox checked={!data.hide_ai_marks} disabled={action.busy} onCheckedChange={save} />
        {u("marks.show")}
      </Label>
      {action.feedback}
    </Part>
  );
}

export default function UsePanel({ providers }: { providers: Named[] }) {
  const load = useLoad("ai use", () => request<Use>("GET", "/admin/ai/use"));
  const [saved, setSaved] = useState(false);
  const action = useAction();
  const use = load.data;
  if (!use) return <Pending load={load} />;
  const done = () => {
    setSaved(true);
    load.reload();
  };
  const cancel = (job: Job) =>
    action.run(() => request("DELETE", `/admin/ai/jobs/${encodeURIComponent(job.id)}`).then(load.reload));
  return (
    <>
      <SettingsForm key={use.version} use={use} providers={providers} onSaved={done} />
      <p role="status">{saved && u("saved")}</p>
      <MarksPart />
      <Part title={u("use")}>
        <UseTable use={use} />
      </Part>
      <Part title={u("jobs")}>
        {action.feedback}
        <JobTable jobs={use.jobs} onCancel={cancel} />
      </Part>
    </>
  );
}
