// What the AI settings hold and how a form edits them (ADR 0098).

export type Limit = { tokens: number | null; amount: number | null };
export type Price = { input: number; output: number };
export type Profile = {
  provider: string;
  model: string;
  max_tokens: number;
  temperature: number | null;
  effort: string;
  limit: Limit;
};
export type Settings = {
  currency: string;
  limit: Limit;
  prices: Record<string, Price>;
  tasks: Record<string, Profile>;
};
export type Task = { name: string; classes: string[]; max_tokens: number };
export type TaskUse = {
  task: string;
  calls: number;
  input_tokens: number;
  output_tokens: number;
  cost_micros: number;
};
export type Job = {
  id: string;
  task: string;
  target: string;
  provider: string;
  model: string;
  status: string;
  reason: string;
  created_at: string;
};
export type Use = {
  settings: Settings;
  version: number;
  tasks: Task[];
  use: TaskUse[];
  jobs: Job[];
};

export const OFF: Profile = {
  provider: "",
  model: "",
  max_tokens: 0,
  temperature: null,
  effort: "",
  limit: { tokens: null, amount: null },
};

// An empty field is "no limit", or "the usual value": never zero, which would stop everything.
export const numberOf = (text: string) => (text.trim() === "" ? null : Number(text));
export const textOf = (value: number | null) => (value === null ? "" : String(value));

// The models a price is asked for: those the tasks that are on would use.
export function modelsInUse(settings: Settings, providers: { id: string; model: string }[]) {
  const models = Object.values(settings.tasks)
    .filter((profile) => profile.provider)
    .map((profile) => profile.model || (providers.find((p) => p.id === profile.provider)?.model ?? ""));
  return [...new Set(models)].filter(Boolean).sort();
}

export const total = (use: TaskUse[]) => ({
  calls: use.reduce((sum, one) => sum + one.calls, 0),
  tokens: use.reduce((sum, one) => sum + one.input_tokens + one.output_tokens, 0),
  cost: use.reduce((sum, one) => sum + one.cost_micros, 0),
});

export const count = (value: number) => value.toLocaleString("en");

// An amount from millionths. Four decimals: one request often costs less than a cent.
export const money = (micros: number, currency: string) =>
  `${(micros / 1e6).toLocaleString("en", { minimumFractionDigits: 2, maximumFractionDigits: 4 })} ${currency}`;
