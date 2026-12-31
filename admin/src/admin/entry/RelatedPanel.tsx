import {
  ArrowDownIcon,
  ArrowUpIcon,
  EyeOffIcon,
  PinIcon,
  EyeIcon,
  XIcon,
  type LucideIcon,
} from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { format, type Values } from "../../i18n";
import { request, type Collection } from "../api";
import { useLoad } from "../load";
import type { EntryShape } from "../model";
import { Labelled, Pending } from "../ui";
import { entryChoices } from "./options";
import { choicesOf, find, full, moved, put, stored, without, type Choices, type Names } from "./related";

// Spec: F-RECH-03, ADR-0093: the entries shown as related to this one. Editors pin some, hide others,
// and the server fills the rest. A chunk of its own, for the collections that show related entries.

const words = {
  title: "Related entries",
  help: "Pinned entries come first, in this order. Entries that share the most terms follow. Only published entries show on the site. Suggestions are made from the entry as last saved.",
  pinned: "Pinned",
  "pinned.none": "Nothing is pinned.",
  suggested: "Suggested",
  "suggested.none": "No other entry to suggest.",
  terms: "{count} shared terms",
  "terms.one": "1 shared term",
  similar: "Similar content",
  offline: "Not published",
  hidden: "Hidden",
  unknown: "An entry that is gone or that you may not see",
  refresh: "Refresh suggestions",
  collection: "Pin from",
  entry: "Entry to pin",
  choose: "Choose an entry",
  pin: "Pin {name}",
  "pin.chosen": "Pin this entry",
  hide: "Hide {name}",
  up: "Move {name} up",
  down: "Move {name} down",
  unpin: "Unpin {name}",
  restore: "Stop hiding {name}",
  "said.pin": "{name} is pinned.",
  "said.hide": "{name} is hidden.",
  "said.move": "{name} is number {number} of {count}.",
  "said.unpin": "{name} is no longer pinned.",
  "said.restore": "{name} is no longer hidden.",
};
const w = (key: keyof typeof words, values?: Values) => format(words[key], values);

// The property of an entry's data that holds the choices.
const RELATED = "_related";

const SAID = {
  pin: "said.pin",
  hide: "said.hide",
  up: "said.move",
  down: "said.move",
  unpin: "said.unpin",
  restore: "said.restore",
} as const;

type Action = {
  key: "pin" | "hide" | "up" | "down" | "unpin" | "restore";
  icon: LucideIcon;
  off?: boolean;
  run: () => void;
};

function Row({
  id,
  name,
  locked,
  actions,
  children,
}: {
  id: string;
  name: string;
  // Whoever may not write the choices has no button.
  locked: boolean;
  actions: Action[];
  children?: ReactNode;
}) {
  return (
    <li data-id={id} className="flex items-center gap-1">
      <span className="flex min-w-0 flex-1 flex-col items-start gap-1 text-sm break-words">
        {name}
        {children}
      </span>
      {!locked &&
        actions.map(({ key, icon: Icon, off, run }) => (
          <Button
            key={key}
            type="button"
            variant="ghost"
            size="icon-sm"
            data-action={key}
            disabled={off}
            aria-label={w(key, { name })}
            title={w(key, { name })}
            onClick={run}
          >
            <Icon aria-hidden="true" />
          </Button>
        ))}
    </li>
  );
}

function List({ title, none, children }: { title: string; none?: string; children: ReactNode[] }) {
  if (children.length === 0 && !none) return null;
  return (
    <section aria-label={title} className="flex flex-col gap-1">
      <h4 className="text-xs font-medium text-muted-foreground">{title}</h4>
      {children.length > 0 ? (
        <ul className="flex flex-col gap-1">{children}</ul>
      ) : (
        <p className="text-xs text-muted-foreground">{none}</p>
      )}
    </section>
  );
}

// The collections of entries: global content and menus have no page to point to.
const collections = () =>
  request<{ collections: Collection[] }>("GET", "/collections").then((all) =>
    all.collections.filter((c) => !c.kind),
  );

function Picker(props: { from: string; taken: string[]; onPin: (id: string, name: string) => void }) {
  const [handle, setHandle] = useState(props.from);
  const all = useLoad("collections", collections);
  const load = useLoad(handle, () => entryChoices(handle));
  const [chosen, setChosen] = useState("");
  const entries = load.data?.entries.filter(({ entry }) => !props.taken.includes(entry.id));
  const picked = entries?.find(({ entry }) => entry.id === chosen);
  return (
    <>
      <Labelled label={w("collection")}>
        {(control) => (
          <NativeSelect
            {...control}
            className="w-full"
            value={handle}
            onChange={(e) => setHandle(e.target.value)}
          >
            {(all.data ?? []).map((c) => (
              <NativeSelectOption key={c.handle} value={c.handle}>
                {c.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Labelled>
      {entries ? (
        <Labelled label={w("entry")}>
          {(control) => (
            <NativeSelect
              {...control}
              className="w-full"
              value={picked ? chosen : ""}
              onChange={(e) => setChosen(e.target.value)}
            >
              <NativeSelectOption value="">{w("choose")}</NativeSelectOption>
              {entries.map(({ entry, name }) => (
                <NativeSelectOption key={entry.id} value={entry.id}>
                  {name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </Labelled>
      ) : (
        <Pending load={load} />
      )}
      {/* Pinned by a button: arrow keys change a closed list at each press on some systems. */}
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="self-start"
        disabled={!picked}
        onClick={() => picked && props.onPin(picked.entry.id, picked.name)}
      >
        {w("pin.chosen")}
      </Button>
    </>
  );
}

type Props = {
  collection: string;
  id: string;
  // The entries of the collection have a title.
  shape: EntryShape;
  data: Record<string, unknown>;
  readOnly: string[];
  change: (patch: Record<string, unknown>) => void;
};

function Panel({ collection, id, shape, data, readOnly, change: write }: Props) {
  const disabled = readOnly.includes(RELATED);
  const [choices, setChoices] = useState(() => choicesOf(data[RELATED]));
  const [names, setNames] = useState<Names>({});
  const [said, setSaid] = useState("");
  const body = useRef<HTMLDivElement>(null);
  const used = useRef<{ id: string; action: Action["key"] }>(undefined);
  const load = useLoad(`${collection}/${id}`, async () => {
    const found = await find(collection, id, choices.excluded, !!shape.title);
    setNames((known) => ({ ...known, ...found.names }));
    return found.suggestions;
  });
  // A row that moves or goes takes the focus with it: it goes back to the button just used, to another of
  // the row, or to the panel.
  useEffect(() => {
    const last = used.current;
    used.current = undefined;
    if (!last) return;
    const row = body.current?.querySelector(`[data-id="${CSS.escape(last.id)}"]`);
    const button = (which: string) => row?.querySelector<HTMLElement>(`button${which}:enabled`);
    (button(`[data-action="${last.action}"]`) ?? button("") ?? body.current)?.focus();
  }, [choices]);

  const nameOf = (other: string) => names[other] ?? w("unknown");
  const change = (next: Choices, other: string, action: Action["key"], name = nameOf(other)) => {
    used.current = { id: other, action };
    setChoices(next);
    write({ [RELATED]: stored(next) });
    setSaid(w(SAID[action], { name, number: next.pinned.indexOf(other) + 1, count: next.pinned.length }));
  };
  const pick = (other: string, name: string) => {
    setNames((known) => ({ ...known, [other]: name }));
    change(put(choices, "pinned", other), other, "pin", name);
  };
  const { pinned, excluded } = choices;
  const suggestions = load.data?.filter((e) => !pinned.includes(e.id) && !excluded.includes(e.id));
  return (
    <div ref={body} tabIndex={-1} role="group" aria-label={w("title")} className="mt-3 flex flex-col gap-4">
      <p className="text-xs text-muted-foreground">{w("help")}</p>
      <p role="status" className="text-xs text-muted-foreground">
        {said}
      </p>
      <List title={w("pinned")} none={w("pinned.none")}>
        {pinned.map((other, at) => (
          <Row
            key={other}
            id={other}
            name={nameOf(other)}
            locked={disabled}
            actions={[
              {
                key: "up",
                icon: ArrowUpIcon,
                off: at === 0,
                run: () => change(moved(choices, other, -1), other, "up"),
              },
              {
                key: "down",
                icon: ArrowDownIcon,
                off: at === pinned.length - 1,
                run: () => change(moved(choices, other, 1), other, "down"),
              },
              { key: "unpin", icon: XIcon, run: () => change(without(choices, other), other, "unpin") },
            ]}
          />
        ))}
      </List>
      {!disabled && !full(choices, "pinned") && (
        <Picker from={collection} taken={[id, ...pinned]} onPin={pick} />
      )}
      {suggestions ? (
        <List title={w("suggested")} none={w("suggested.none")}>
          {suggestions.map((e) => (
            <Row
              key={e.id}
              id={e.id}
              name={e.title || e.slug}
              locked={disabled}
              actions={[
                {
                  key: "pin",
                  icon: PinIcon,
                  off: full(choices, "pinned"),
                  run: () => change(put(choices, "pinned", e.id), e.id, "pin"),
                },
                {
                  key: "hide",
                  icon: EyeOffIcon,
                  off: full(choices, "excluded"),
                  run: () => change(put(choices, "excluded", e.id), e.id, "hide"),
                },
              ]}
            >
              <span className="text-xs text-muted-foreground">
                {e.reason === "similar"
                  ? w("similar")
                  : w(e.shared_terms === 1 ? "terms.one" : "terms", { count: e.shared_terms ?? 0 })}
              </span>
              {!e.online && <span className="text-xs text-muted-foreground">{w("offline")}</span>}
            </Row>
          ))}
        </List>
      ) : (
        <Pending load={load} />
      )}
      <Button type="button" variant="outline" size="sm" className="self-start" onClick={load.reload}>
        {w("refresh")}
      </Button>
      <List title={w("hidden")}>
        {excluded.map((other) => (
          <Row
            key={other}
            id={other}
            name={nameOf(other)}
            locked={disabled}
            actions={[
              {
                key: "restore",
                icon: EyeIcon,
                run: () => change(without(choices, other), other, "restore"),
              },
            ]}
          />
        ))}
      </List>
    </div>
  );
}

// Nothing is asked of the server until the section is opened.
export default function RelatedPanel(props: Props) {
  const [opened, setOpened] = useState(false);
  return (
    <details className="admin-fields" onToggle={(event) => event.currentTarget.open && setOpened(true)}>
      <summary>{w("title")}</summary>
      {opened && <Panel {...props} />}
    </details>
  );
}
