import { describe, expect, it, vi } from "vitest";
import shipped from "../../../../core/help/catalog/en.json";
import { screenName } from "../help/catalog";
import { routeOf } from "../router";
import { actionCommands, matching, screenCommands } from "./commands";
import type { ToolsProps } from "./Tools";

const collection = { handle: "articles", name: "Articles", sort: "date" };

const props = (may: boolean, canCreate: boolean) => {
  const given: ToolsProps & { onHelp: () => void } = {
    route: routeOf(""),
    session: {
      user: { id: "u", email: "ada@example.com", name: "Ada" },
      csrf_token: "",
      permissions: {
        manage_schema: may,
        manage_styles: may,
        manage_settings: may,
        read_media: may,
        delete_media: may,
        read_users: may,
        read_audit: may,
        manage_webhooks: may,
        manage_imports: may,
        manage_help: may,
        manage_extensions: may,
        manage_templates: may,
      },
    },
    screens: [["#/collections", "nav.collections", true]],
    onSignOut: () => undefined,
    onHelp: () => undefined,
  };
  const listed = [{ ...collection, can_create: canCreate }];
  return [given, listed] as [typeof given, typeof listed];
};

const ids = (may: boolean, canCreate: boolean) => actionCommands(...props(may, canCreate)).map((c) => c.id);

describe("F-RECH-01: the palette offers what the session may do", () => {
  // ADR-0037: the entry's tab of the editor's sidebar is offered on an entry's own screen, and only there.
  it("offers the entry's settings on an entry's screen only", () => {
    const [given, listed] = props(true, true);
    const on = (hash: string) => actionCommands(given, listed, hash).map((c) => c.id);
    expect(on("#/collections/articles/e1")).toContain("entrySettings");
    expect(on("#/globals/site")).toContain("entrySettings");
    expect(on("#/collections/articles")).not.toContain("entrySettings");
    expect(on("#/home")).not.toContain("entrySettings");
  });

  it("leaves out what it may not", () => {
    expect(ids(false, false)).toEqual(["help", "signOut"]);
    expect(ids(true, true)).toEqual([
      "new:articles",
      "fields:articles",
      "newCollection",
      "fieldSets",
      "upload",
      "help",
      "signOut",
    ]);
  });

  it("goes to the sections it is given and to each collection", () => {
    expect(screenCommands(...props(false, false)).map((c) => c.label)).toEqual([
      "Collections",
      "Open Articles",
    ]);
  });

  it("opens a menu and global content on their own screens, with nothing to add (F-CONT-07)", () => {
    const [given] = props(true, true);
    const singles = (["menu", "global"] as const).map((kind) => ({
      ...collection,
      handle: kind,
      name: kind,
      kind,
      can_create: true,
    }));
    expect(actionCommands(given, singles).map((c) => c.id)).toEqual([
      "fields:global",
      "newCollection",
      "fieldSets",
      "upload",
      "help",
      "signOut",
    ]);
    const went: string[] = [];
    vi.stubGlobal("window", { location: { assign: (to: string) => went.push(to) } });
    for (const c of screenCommands(given, singles).slice(1)) c.run();
    vi.unstubAllGlobals();
    expect(went).toEqual(["#/menus/menu", "#/globals/global"]);
  });

  it("matches every word typed, in any order", () => {
    const commands = actionCommands(...props(true, true));
    expect(matching(commands, " articles NEW ").map((c) => c.id)).toEqual(["new:articles"]);
    expect(matching(commands, "")).toHaveLength(commands.length);
  });
});

describe("F-AIDE-01: every screen has a help text, which the server ships", () => {
  it.each([
    "#/collections",
    "#/new-collection",
    "#/collections/articles",
    "#/collections/articles/e1",
    "#/fields/articles",
    "#/field-sets",
    "#/media",
    "#/menus",
    "#/menus/header",
    "#/globals",
    "#/globals/site",
    "#/seo",
    "#/settings/general",
    "#/settings/redirects",
    "#/settings/ai",
    "#/settings/providers",
    "#/settings/traffic",
    "#/users",
    "#/users/u1",
    "#/roles",
    "#/audit",
    "#/webhooks",
    "#/extensions",
    "#/help",
    "#/profile",
  ])("%s", (hash) => {
    const key = `screen.${screenName(routeOf(hash))}`;
    expect((shipped as Record<string, { panel?: string }>)[key]?.panel).toBeTruthy();
  });
});
