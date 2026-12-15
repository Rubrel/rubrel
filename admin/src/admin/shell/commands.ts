import type { ReactNode } from "react";
import { collectionPath, request, type Collection, type Entry, type Session } from "../api";
import type { Asset } from "../media/api";
import { m } from "../messages";
import { shapeOf, type Model } from "../model";
import { go, href } from "../router";
import type { ToolsProps } from "./Tools";
import { s } from "./messages";

// What the palette offers (F-RECH-01, ADR 0056): screens and the forms that act, for what the session
// may do, and the content it may read. Writing stays on the screens: nothing here changes content.

// A command either runs at once, or has a view of its own (`view`) that takes the palette's place: the
// capabilities that act on the server confirm, run and say what happened there.
export type Command = {
  id: string;
  label: string;
  hint?: string;
  run: () => void;
  view?: (onClose: () => void) => ReactNode;
};

// The collections the server lists for this caller, each with what may be done in it.
export async function loadCollections(): Promise<Collection[]> {
  const { collections } = await request<{ collections: Collection[] }>("GET", "/collections");
  const details = await Promise.allSettled(
    collections.map((c) => request<Collection>("GET", collectionPath(c.handle))),
  );
  return details.map((found, i) =>
    found.status === "fulfilled" ? found.value : (collections[i] as Collection),
  );
}

// Goes to a screen, then puts the focus in one of its controls once it is there.
function goAndFocus(to: string, selector: string) {
  const here = window.location.hash === to;
  const stale = here ? null : document.querySelector(selector);
  const focus = () => {
    const found = document.querySelector<HTMLElement>(selector);
    if (!found || found === stale || window.location.hash !== to) return false;
    found.focus();
    // The control that opens a dialog opens it: the form is where the person goes next.
    if (found.hasAttribute("data-open")) found.click();
    return true;
  };
  go(to);
  // After the dialog has given the focus back.
  setTimeout(() => {
    if (focus()) return;
    const observer = new MutationObserver(() => focus() && observer.disconnect());
    observer.observe(document.body, { childList: true, subtree: true });
    setTimeout(() => observer.disconnect(), 5000);
  });
}

const command = (id: string, label: string, to: string): Command => ({ id, label, run: () => go(to) });

// A menu and global content hold one entry and have screens of their own (ADR 0055).
const screenOf = (c: Collection) => (c.kind ? href.single(c.kind, c.handle) : href.entries(c.handle));

export function screenCommands({ screens }: ToolsProps, collections: Collection[]): Command[] {
  return [
    ...screens.map(([to, label]) => command(to, m(label), to)),
    ...collections.map((c) => command(`open:${c.handle}`, s("palette.open", { name: c.name }), screenOf(c))),
  ];
}

function collectionCommands(may: Session["permissions"], c: Collection): Command[] {
  const list: Command[] = [];
  if (c.can_create && !c.kind) {
    list.push({
      id: `new:${c.handle}`,
      label: s("palette.newEntry", { name: c.name }),
      run: () => goAndFocus(href.entries(c.handle), "[data-open]"),
    });
  }
  // The fields of a menu are fixed.
  if (may.manage_schema && c.kind !== "menu") {
    list.push(command(`fields:${c.handle}`, s("palette.fields", { name: c.name }), href.fields(c.handle)));
  }
  return list;
}

export function actionCommands(
  props: ToolsProps & { onHelp: () => void },
  collections: Collection[],
): Command[] {
  const may = props.session.permissions;
  const manage = may.manage_schema
    ? [
        command("newCollection", m("collections.new"), href.newCollection),
        command("fieldSets", s("palette.fieldSets"), href.fieldSets()),
      ]
    : [];
  const upload = may.read_media
    ? [
        {
          id: "upload",
          label: s("palette.upload"),
          run: () => goAndFocus(href.media, ".media-upload button"),
        },
      ]
    : [];
  return [
    ...collections.flatMap((c) => collectionCommands(may, c)),
    ...manage,
    ...upload,
    { id: "help", label: s("palette.shortcuts"), run: props.onHelp },
    { id: "signOut", label: m("session.signOut"), run: props.onSignOut },
  ];
}

// Every word typed appears in the label, in any order.
export function matching(commands: Command[], typed: string): Command[] {
  const words = typed.toLowerCase().split(/\s+/).filter(Boolean);
  return commands.filter((c) => words.every((word) => c.label.toLowerCase().includes(word)));
}

const PER_SOURCE = "5";

async function entriesMatching(c: Collection, typed: string): Promise<Command[]> {
  const title = c.model && shapeOf(c.model as Model).title?.key;
  const field = title ?? "slug";
  const query = new URLSearchParams({
    filter: JSON.stringify({ [field]: { contains: typed } }),
    fields: ["slug", ...(title ? [title] : [])].join(","),
    sort: "-updated_at",
    "page[size]": PER_SOURCE,
  });
  const { entries } = await request<{ entries: Entry[] }>(
    "GET",
    `${collectionPath(c.handle)}/entries?${query}`,
  );
  return entries.map((entry) => ({
    ...command(
      entry.id,
      String((title && entry.data?.[title]) || entry.slug || m("entries.untitled")),
      href.entry(c.handle, entry.id),
    ),
    hint: c.name,
  }));
}

async function assetsMatching(typed: string): Promise<Command[]> {
  const query = new URLSearchParams({ q: typed, "page[size]": PER_SOURCE });
  const { assets } = await request<{ assets: Asset[] }>("GET", `/assets?${query}`);
  return assets.map((asset) => ({
    ...command(asset.id, asset.filename, href.asset(asset.id)),
    hint: s("palette.file"),
  }));
}

export type Found = { results: Command[]; failed: boolean };

// Each collection is asked on its own; one that refuses does not hide the others.
export async function searchContent(
  may: Session["permissions"],
  collections: Collection[],
  typed: string,
): Promise<Found> {
  // The one entry of a menu or of global content has no title: its "Open" command finds it.
  const asked = collections.filter((c) => !c.kind).map((c) => entriesMatching(c, typed));
  if (may.read_media) asked.push(assetsMatching(typed));
  const answers = await Promise.allSettled(asked);
  return {
    results: answers.flatMap((a) => (a.status === "fulfilled" ? a.value : [])),
    failed: answers.some((a) => a.status === "rejected"),
  };
}
