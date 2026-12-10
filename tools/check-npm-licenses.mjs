// Checks the licences of the admin's shipped npm dependencies against harness/licenses-allowlist.txt,
// the allow-list shared with the Go gate (ADR 0010). devDependencies are build and harness tools: they
// are not distributed with the product (docs/specs/Harness.md), so only production dependencies count.
// Run from admin/ (npm run licenses).
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";

const allowlist = readFileSync(new URL("../harness/licenses-allowlist.txt", import.meta.url), "utf8")
  .split("\n")
  .map((line) => line.trim())
  .filter((line) => line && !line.startsWith("#"));

execFileSync(
  "node_modules/.bin/license-checker-rseidelsohn",
  ["--production", "--excludePrivatePackages", "--summary", "--onlyAllow", allowlist.join(";")],
  { stdio: "inherit" },
);
