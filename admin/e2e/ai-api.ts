import type { Page } from "@playwright/test";

// The AI settings, use and jobs as the server answers them (ADR 0098), for the specs that fake the API.

export const aiProvider = {
  id: "p1",
  name: "Claude",
  kind: "anthropic",
  base_url: "https://api.anthropic.com",
  model: "claude-haiku-5-5",
  key: "stored",
  key_hint: "wxyz",
  consent: { classes: ["text"], given_by: "Ada", given_at: "2026-12-15T09:00:00Z" },
};

export const aiUse = () => ({
  settings: {
    currency: "EUR",
    limit: { tokens: 1_000_000 as number | null, amount: null as number | null },
    prices: {} as Record<string, unknown>,
    tasks: {} as Record<string, unknown>,
  },
  version: 0,
  tasks: [
    { name: "image.alt", classes: ["media"], max_tokens: 2000 },
    { name: "entry.summary", classes: ["text"], max_tokens: 2000 },
  ],
  since: "2026-12-01T00:00:00Z",
  use: [] as unknown[],
  jobs: [] as unknown[],
});

// fakeUse answers the use of AI in memory and records what is written.
export async function fakeUse(page: Page, use = aiUse()) {
  const writes: { route: string; body: unknown }[] = [];
  await page.route(/\/api\/v1\/admin\/ai\/(use|settings|jobs)/, (route) => {
    const request = route.request();
    if (request.method() === "GET") return route.fulfill({ json: use });
    const path = new URL(request.url()).pathname.replace("/api/v1/admin/ai", "");
    const body = request.postDataJSON() as { settings: typeof use.settings } | null;
    writes.push({ route: `${request.method()} ${path}`, body });
    if (body) Object.assign(use, { settings: body.settings, version: use.version + 1 });
    else use.jobs = [];
    return route.fulfill({ status: 204 });
  });
  return writes;
}

// fakeAssist answers the suggestions of one target in memory: a job is done at the second look, and an
// approval calls back what the server would write.
export async function fakeAssist(page: Page, task: string, before: object, after: object, apply: () => void) {
  const one = { id: "s1", task, provider: "Claude", model: "claude-haiku-5-5", before, after };
  const state = {
    tasks: [task],
    jobs: [] as unknown[],
    suggestions: [] as unknown[],
    applied: [] as unknown[],
  };
  const calls: string[] = [];
  await page.route(/\/api\/v1\/admin\/ai\/(assist|suggestions)/, (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/api/v1/admin/ai", "");
    if (request.method() === "GET") {
      const answer = structuredClone(state);
      if (state.jobs.length > 0) Object.assign(state, { jobs: [], suggestions: [one] });
      return route.fulfill({ json: answer });
    }
    calls.push(`${request.method()} ${path}`);
    if (path === "/assist") state.jobs = [{ task, status: "queued", reason: "" }];
    else state.suggestions = [];
    if (path.endsWith("/approval")) {
      state.applied = [one];
      apply();
    }
    return route.fulfill({ status: 204 });
  });
  return { state, calls };
}
