import { describe, expect, it } from "vitest";
import type { Role } from "./api";
import { ungranted } from "./grants";

const role = (permission: string, more: Partial<Role> = {}) =>
  ({ grants: [{ permission, scope: "all" }], unrestricted: false, for_agents: false, ...more }) as Role;

describe("ungranted", () => {
  const collections = [{ handle: "articles" }, { handle: "art" }, { handle: "pages" }];

  it("lists the collections no role for people holds anything on", () => {
    const roles = [
      role("entries:articles.read"),
      role("entries:art.read", { for_agents: true }),
      role("entries:pages.read", { unrestricted: true }),
    ];
    expect(ungranted(collections, roles).map((c) => c.handle)).toEqual(["art", "pages"]);
  });
});
