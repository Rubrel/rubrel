import { describe, expect, it } from "vitest";
import { safeUrl } from "./safe-url";

// Spec: ADR-0037 (block links rendered safely).
describe("safeUrl", () => {
  it.each(["https://a.test", "http://a.test/x", "mailto:a@b.test", "/page", "#top", " https://a.test "])(
    "keeps %j",
    (url) => expect(safeUrl(url)).toBe(url.trim()),
  );

  it.each([
    "javascript:alert(1)",
    "JAVASCRIPT:x",
    "data:text/html,x",
    "//evil.test",
    "vbscript:x",
    "/\\evil.test",
    "/\t/evil.test",
    "/\n/evil.test",
    "/\r/evil.test",
    "java\tscript:alert(1)",
    "",
    42,
    null,
  ])("rejects %j", (url) => expect(safeUrl(url)).toBeNull());
});
