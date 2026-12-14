import { describe, expect, it } from "vitest";
import { routeOf } from "../router";
import { actionCommands, matching, screenCommands } from "./commands";
import { en, helpKey } from "./messages";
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

  it("matches every word typed, in any order", () => {
    const commands = actionCommands(...props(true, true));
    expect(matching(commands, " articles NEW ").map((c) => c.id)).toEqual(["new:articles"]);
    expect(matching(commands, "")).toHaveLength(commands.length);
  });
});

describe("F-AIDE-01: every screen has a help text", () => {
  it.each([
    "#/collections",
    "#/new-collection",
    "#/collections/articles",
    "#/collections/articles/e1",
    "#/fields/articles",
    "#/field-sets",
    "#/media",
    "#/seo",
    "#/users",
    "#/users/u1",
    "#/roles",
    "#/audit",
    "#/profile",
  ])("%s", (hash) => {
    expect(en[helpKey(routeOf(hash))]).toBeTruthy();
  });
});
