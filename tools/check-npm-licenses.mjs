// Checks the licenses of the admin's shipped npm dependencies against harness/licenses-allowlist.txt,
// the allowlist shared with the Go gate (ADR 0010). devDependencies are build and harness tools: they
// are not distributed with the product (docs/specs/Harness.md), so only production packages count.
// Reads admin/package-lock.json directly (npm marks dev-only packages with "dev": true) instead of a
// third-party license checker, whose own dependency tree carried known vulnerabilities.
// Usage: node tools/check-npm-licenses.mjs [path/to/package-lock.json]
import { readFileSync } from "node:fs";

const allowed = new Set(
  readFileSync(new URL("../harness/licenses-allowlist.txt", import.meta.url), "utf8")
    .split("\n")
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith("#")),
);

const lockPath = process.argv[2] ?? new URL("../admin/package-lock.json", import.meta.url);
const lock = JSON.parse(readFileSync(lockPath, "utf8"));
if (lock.lockfileVersion < 2 || !lock.packages) {
  console.error("::error::package-lock.json must be lockfileVersion 2 or later (packages map).");
  process.exit(1);
}

// Minimal SPDX expression evaluator: OR needs one allowed side, AND needs both, WITH keeps the base
// license. Parentheses are supported; anything unparsable is rejected.
function isAllowed(expression) {
  const tokens = expression.replace(/[()]/g, " $& ").trim().split(/\s+/);
  let pos = 0;
  const peek = () => tokens[pos];
  function primary() {
    const token = tokens[pos++];
    if (token === "(") {
      const value = or();
      if (tokens[pos++] !== ")") throw new Error("unbalanced parentheses");
      return value;
    }
    if (!token || ["AND", "OR", "WITH", ")"].includes(token)) throw new Error(`unexpected ${token}`);
    if (peek() === "WITH") pos += 2;
    return allowed.has(token.replace(/\+$/, ""));
  }
  function and() {
    let value = primary();
    while (peek() === "AND") {
      pos++;
      value = primary() && value;
    }
    return value;
  }
  function or() {
    let value = and();
    while (peek() === "OR") {
      pos++;
      value = and() || value;
    }
    return value;
  }
  const result = or();
  if (pos !== tokens.length) throw new Error("trailing tokens");
  return result;
}

const failures = [];
let checked = 0;
for (const [path, meta] of Object.entries(lock.packages)) {
  if (path === "" || meta.dev || meta.link) continue;
  checked++;
  const name = path.replace(/^.*node_modules\//, "");
  const license = typeof meta.license === "string" ? meta.license : undefined;
  if (!license) {
    failures.push(`${name}@${meta.version}: no license declared`);
    continue;
  }
  let ok;
  try {
    ok = isAllowed(license);
  } catch (error) {
    failures.push(`${name}@${meta.version}: unparsable license "${license}" (${error.message})`);
    continue;
  }
  if (!ok) failures.push(`${name}@${meta.version}: ${license}`);
}

if (failures.length > 0) {
  for (const failure of failures) console.error(`::error::License not allowed: ${failure}`);
  process.exit(1);
}
console.log(`${checked} production npm packages, all licenses allowed.`);
