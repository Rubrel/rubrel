/// <reference types="node" />
import { createInterface } from "node:readline";
import { renderPage, RenderFailure } from "./page";
import type { ThemeServer, View } from "./types";

// The renderer program (ADR 0039): one JSON message per line on stdin and stdout. A handshake first,
// then one request at a time: {"id", "view"} in, {"id", "page"} or {"id", "error"} out, and
// {"id", "ping"} answered with {"id", "pong"}. Logs go to stderr as JSON lines.
export const PROTOCOL = 1;

type Request = { id: number; view?: View; ping?: boolean };

export function handle(theme: ThemeServer, line: string): string {
  let request: Request;
  try {
    request = JSON.parse(line) as Request;
  } catch {
    return JSON.stringify({ id: 0, error: { kind: "protocol", message: "the request is not JSON" } });
  }
  const id = request.id;
  if (request.ping) return JSON.stringify({ id, pong: true });
  try {
    return JSON.stringify({ id, page: renderPage(theme, request.view as View) });
  } catch (error) {
    if (error instanceof RenderFailure) return JSON.stringify({ id, error: error.toJSON() });
    return JSON.stringify({ id, error: { kind: "render", message: String(error) } });
  }
}

export function serve(theme: ThemeServer): void {
  const lines = createInterface({ input: process.stdin, crlfDelay: Infinity });
  process.stdout.write(
    JSON.stringify({ ready: true, protocol: PROTOCOL, theme: `${theme.name}@${theme.version}` }) + "\n",
  );
  lines.on("line", (line) => process.stdout.write(handle(theme, line) + "\n"));
  lines.on("close", () => process.exit(0));
}
