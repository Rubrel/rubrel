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
