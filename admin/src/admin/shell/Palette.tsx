import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { SearchIcon } from "lucide-react";
import { useEffect, useEffectEvent, useId, useState, type KeyboardEvent } from "react";
import { Modal } from "../../editor/Modal";
import type { Collection } from "../api";
import { latest } from "../lists/recent";
import { useLoad } from "../load";
import { shapeOf, type Model } from "../model";
import { go, href } from "../router";
import {
  actionCommands,
  loadCollections,
  matching,
  screenCommands,
  searchContent,
  type Command,
  type Found,
} from "./commands";
import { s } from "./messages";
import type { ToolsProps } from "./Tools";

// Spec: F-RECH-01, ADR 0056: search and actions across the admin.

// The content matching what is typed, asked for after a pause; a late answer to an older word is dropped.
function useContent(typed: string, search: (typed: string) => Promise<Found>) {
  const [answer, setAnswer] = useState<Found & { typed: string }>({ typed: "", results: [], failed: false });
  const word = typed.trim();
  const wanted = word.length >= 2 ? word : "";
  const run = useEffectEvent(search);
  useEffect(() => {
    if (!wanted) return;
    let current = true;
    const timer = setTimeout(() => {
      void run(wanted).then((found) => current && setAnswer({ ...found, typed: wanted }));
    }, 200);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [wanted]);
  const fresh = answer.typed === wanted;
  return {
    pending: wanted !== "" && !fresh,
    results: wanted && fresh ? answer.results : [],
    failed: wanted !== "" && fresh && answer.failed,
  };
}

type Group = { title: string; commands: Command[] };

// A search box driving a grouped listbox (WAI-ARIA combobox): the focus stays in the box, the arrows
// move the active option, round the ends, and Enter runs it. Escape is the dialog's.
function Combobox(props: {
  typed: string;
  onTyped: (typed: string) => void;
  groups: Group[];
  onRun: (command: Command) => void;
  onClose: () => void;
}) {
  const id = useId();
  const [active, setActive] = useState(0);
  const commands = props.groups.flatMap((group) => group.commands);
  const current = Math.max(0, Math.min(active, commands.length - 1));
  const optionId = (index: number) => `${id}-${index}`;
  useEffect(() => {
    document.getElementById(`${id}-${current}`)?.scrollIntoView({ block: "nearest" });
  }, [id, current]);
  const onKeyDown = (event: KeyboardEvent) => {
    if (event.nativeEvent.isComposing || event.metaKey || event.ctrlKey || event.altKey) return;
    const step = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
    if (step && commands.length) {
      event.preventDefault();
      setActive((current + step + commands.length) % commands.length);
    } else if (event.key === "Enter") {
      event.preventDefault();
      const command = commands[current];
      if (command) props.onRun(command);
    }
  };
  let index = 0;
  return (
    <>
      <div className="flex items-center gap-2 border-b px-3 py-2">
        <SearchIcon aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
        <Input
          type="text"
          role="combobox"
          aria-label={s("palette.input")}
          aria-expanded="true"
          aria-autocomplete="list"
          aria-controls={`${id}-list`}
          aria-activedescendant={commands.length ? optionId(current) : undefined}
          className="h-10 min-w-0 flex-1 border-0 bg-transparent px-1 text-base shadow-none"
          placeholder={s("palette.input")}
          autoComplete="off"
          spellCheck={false}
          value={props.typed}
          onChange={(event) => {
            props.onTyped(event.target.value);
            setActive(0);
          }}
          onKeyDown={onKeyDown}
        />
        <Button variant="ghost" size="sm" onClick={props.onClose}>
          {s("palette.close")}
        </Button>
      </div>
      <div
        id={`${id}-list`}
        role="listbox"
        aria-label={s("palette.label")}
        className="max-h-[min(24rem,60dvh)] overflow-y-auto overscroll-contain p-2"
      >
        {props.groups.map((group) =>
          group.commands.length === 0 ? null : (
            <div key={group.title} role="group" aria-label={group.title}>
              <div aria-hidden="true" className="px-2 pt-2 pb-1 text-xs font-medium text-muted-foreground">
                {group.title}
              </div>
              {group.commands.map((command) => {
                const at = index++;
                return (
                  <div
                    key={command.id}
                    id={optionId(at)}
                    role="option"
                    aria-selected={at === current}
                    className="flex min-h-9 cursor-pointer items-center justify-between gap-3 rounded-sm px-2 py-1.5 wrap-anywhere aria-selected:bg-muted"
                    onPointerMove={() => setActive(at)}
                    onClick={() => props.onRun(command)}
                  >
                    <span>{command.label}</span>
                    {command.hint && (
                      <span className="max-w-2/5 shrink-0 text-xs text-muted-foreground">{command.hint}</span>
                    )}
                  </div>
                );
              })}
            </div>
          ),
        )}
      </div>
    </>
  );
}

// Under the list: that nothing matches, the keys, and what a screen reader hears of the results.
function Foot({
  busy,
  typed,
  count,
  failed,
}: {
  busy: boolean;
  typed: string;
  count: number;
  failed: boolean;
}) {
  const found = typed ? s("palette.found", { count }) : "";
  return (
    <>
      {!busy && count === 0 && (
        <p className="px-3 py-2 text-xs text-muted-foreground">{s("palette.empty")}</p>
      )}
      <p aria-hidden="true" className="border-t px-3 py-1.5 text-xs text-muted-foreground max-sm:hidden">
        {s("palette.keys")}
      </p>
      <p role="status" className="px-3 pb-2 text-xs text-muted-foreground empty:hidden">
        {busy ? s("palette.searching") : found}
        {failed && ` ${s("palette.failed")}`}
      </p>
    </>
  );
}

type Props = ToolsProps & { onClose: () => void; onHelp: () => void };

// The entries last worked on, offered before anything is typed: Enter goes back to the latest.
function useRecent(collections: Collection[] | undefined): Command[] {
  const recent = useLoad(`palette-recent:${!!collections}`, () =>
    latest(
      (collections ?? [])
        .filter((c) => !c.kind && c.model)
        .slice(0, 6)
        .map((c) => ({ collection: c, shape: shapeOf(c.model as Model) })),
      5,
    ),
  ).data;
  return (recent ?? []).map((r) => ({
    id: `recent:${r.entry.id}`,
    label: r.name,
    hint: r.collection.name,
    run: () => go(href.entry(r.collection.handle, r.entry.id)),
  }));
}

// What the server lets this person run on the entry that is open, when one is.
function useEntryCommands(route: ToolsProps["route"]) {
  const at = route.screen === "entry" ? route : null;
  return useLoad(`palette:${at?.id}`, () =>
    at ? import("./entryCommands").then((m) => m.entryCommands(at)) : Promise.resolve([]),
  ).data;
}

export default function Palette(props: Props) {
  const [acting, setActing] = useState<Command | null>(null);
  const [typed, setTyped] = useState("");
  const load = useLoad("palette", loadCollections);
  const collections = load.data ?? [];
  const entry = useEntryCommands(props.route) ?? [];
  // Asked again once the collections are here, for what was typed before.
  const found = useContent(load.data ? typed : "", (word) =>
    searchContent(props.session.permissions, collections, word),
  );
  const recent = useRecent(load.data);
  const content = typed.trim() ? found.results : recent;
  const screens = matching(screenCommands(props, collections), typed);
  const actions = matching([...entry, ...actionCommands(props, collections)], typed);
  const count = screens.length + actions.length + content.length;
  const busy = (!load.data && !load.error) || found.pending;
  const run = (command: Command) => {
    if (command.view) return setActing(command);
    // Help takes the palette's place; closing first would undo it.
    if (command.id !== "help") props.onClose();
    command.run();
  };
  return (
    <Modal
      className="top-[10dvh] max-h-[80dvh] translate-y-0 gap-0 overflow-hidden p-0 sm:max-w-xl"
      label={s("palette.label")}
      onClose={props.onClose}
    >
      {acting ? (
        acting.view?.(props.onClose)
      ) : (
        <>
          <Combobox
            typed={typed}
            onTyped={setTyped}
            groups={[
              { title: s(typed.trim() ? "palette.content" : "palette.recent"), commands: content },
              { title: s("palette.go"), commands: screens },
              { title: s("palette.actions"), commands: actions },
            ]}
            onRun={run}
            onClose={props.onClose}
          />
          <Foot busy={busy} typed={typed} count={count} failed={found.failed || !!load.error} />
        </>
      )}
    </Modal>
  );
}
