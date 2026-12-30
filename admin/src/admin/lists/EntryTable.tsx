import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ChevronDownIcon, EllipsisIcon } from "lucide-react";
import { useRef, useState, type ReactNode } from "react";
import type { Collection, Entry } from "../api";
import { isMultilingual, languageName, useLocales } from "../languages/locales";
import type { EntryShape } from "../model";
import { go, href } from "../router";
import { StatusBadge } from "../StatusBadge";
import { TableCard } from "../ui";
import { a } from "./action-words";
import { actsFor, type Act } from "./actions";
import { nameOf } from "./name";
import type { TermsView } from "./term-rows";
import { When } from "./When";
import { l, statusName } from "./words";

export type RowHandlers = {
  onAct: (act: Act, entry: Entry) => void;
  onQuickEdit: (entry: Entry) => void;
};

type Props = RowHandlers & {
  collection: Collection;
  shape: EntryShape;
  entries: Entry[];
  selected: ReadonlySet<string>;
  onSelect: (next: ReadonlySet<string>) => void;
  // For a classification: the depth of each term, its parent and its usage.
  terms?: TermsView;
};

// The status, and behind it the steps the entry can take from there.
function Status({ name, entry, acts, onAct }: { name: string; entry: Entry; acts: Act[] } & RowHandlers) {
  const steps = acts.filter((act) => act !== "delete");
  return (
    <>
      {steps.length === 0 ? (
        <StatusBadge status={entry.status} />
      ) : (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={<Button variant="ghost" size="xs" className="-ml-1 gap-1 px-1" />}
            aria-label={a("row.status", { entry: name, status: statusName(entry.status) })}
          >
            <StatusBadge status={entry.status} />
            <ChevronDownIcon aria-hidden="true" />
          </DropdownMenuTrigger>
          <DropdownMenuContent className="w-auto min-w-44">
            {steps.map((act) => (
              <DropdownMenuItem key={act} onClick={() => onAct(act, entry)}>
                {a(`act.${act}`)}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
      {entry.has_unpublished_changes && (
        <span className="block text-xs font-normal text-muted-foreground">{l("entries.online")}</span>
      )}
    </>
  );
}

function RowMenu({
  name,
  entry,
  acts,
  collection,
  onAct,
  onQuickEdit,
}: { name: string; entry: Entry; acts: Act[]; collection: Collection } & RowHandlers) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="ghost" size="icon" />}
        aria-label={l("entries.menu", { entry: name })}
      >
        <EllipsisIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-44">
        <DropdownMenuItem onClick={() => go(href.entry(collection.handle, entry.id))}>
          {a("row.edit")}
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => onQuickEdit(entry)}>{a("row.quick")}</DropdownMenuItem>
        {acts.length > 0 && <DropdownMenuSeparator />}
        {acts.map((act) => (
          <DropdownMenuItem
            key={act}
            variant={act === "delete" ? "destructive" : "default"}
            aria-label={act === "delete" ? l("entries.trashNamed", { entry: name }) : undefined}
            onClick={() => onAct(act, entry)}
          >
            {a(`act.${act}`)}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// A term lies under its parents: each level steps in, with a rule to follow it down.
function TermIndent({ depth, children }: { depth: number; children: ReactNode }) {
  if (depth === 0) return children;
  return (
    <div
      className="border-l border-border pl-3"
      style={{ marginInlineStart: `${(depth - 1) * 1.25}rem` }}
      data-depth={depth}
    >
      {children}
    </div>
  );
}

// How many entries point to a term, once counted.
function Used({ count }: { count?: number }) {
  if (count === undefined) {
    return (
      <span className="text-muted-foreground">
        <span aria-hidden="true">–</span>
        <span className="sr-only">{l("terms.usedUnknown")}</span>
      </span>
    );
  }
  if (count === 0) return <span className="text-muted-foreground">{l("terms.usedNone")}</span>;
  return <>{count === 1 ? l("terms.usedOne") : l("terms.usedCount", { count })}</>;
}

export default function EntryTable(props: Props) {
  const { collection, shape, entries, selected, onSelect, terms } = props;
  const [now] = useState(Date.now);
  // Translations are rows of their own, often under one title: a multilingual site says which is which.
  const multilingual = isMultilingual(useLocales());
  // The row last ticked: Shift extends from it to the row clicked.
  const anchor = useRef("");
  const tick = (id: string, on: boolean, range: boolean) => {
    const ids = entries.map((e) => e.id);
    const from = range ? ids.indexOf(anchor.current) : -1;
    const to = ids.indexOf(id);
    const span = from < 0 ? [id] : ids.slice(Math.min(from, to), Math.max(from, to) + 1);
    const next = new Set(selected);
    for (const each of span) next[on ? "add" : "delete"](each);
    anchor.current = id;
    onSelect(next);
  };
  const chosen = entries.filter((e) => selected.has(e.id)).length;
  return (
    <TableCard>
      {/* On a phone the date gives its room to the title. */}
      <Table className="max-sm:[&_:is(th,td):nth-child(4)]:hidden">
        <TableHeader>
          <TableRow>
            <TableHead scope="col" className="w-px">
              <Checkbox
                aria-label={a("select.all")}
                checked={chosen > 0 && chosen === entries.length}
                indeterminate={chosen > 0 && chosen < entries.length}
                onCheckedChange={(on) => onSelect(new Set(on ? entries.map((e) => e.id) : []))}
              />
            </TableHead>
            <TableHead scope="col">{l(terms ? "terms.term" : "entries.title")}</TableHead>
            <TableHead scope="col">{l("entries.status")}</TableHead>
            <TableHead scope="col">{l(terms ? "terms.used" : "entries.updated")}</TableHead>
            <TableHead scope="col" className="w-px">
              <span className="sr-only">{l("entries.actions")}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {entries.map((entry) => {
            const title = nameOf(shape, entry);
            const language = multilingual ? entry.locale : undefined;
            // What the row's controls call it: two versions of a page must not share a name.
            const name = language ? `${title}, ${language}` : title;
            const acts = actsFor(collection, entry);
            const to = href.entry(collection.handle, entry.id);
            return (
              <TableRow key={entry.id} data-state={selected.has(entry.id) ? "selected" : undefined}>
                <TableCell>
                  <Checkbox
                    aria-label={a("select.one", { entry: name })}
                    checked={selected.has(entry.id)}
                    onCheckedChange={(on, details) =>
                      tick(entry.id, on, (details.event as Partial<globalThis.MouseEvent>).shiftKey === true)
                    }
                  />
                </TableCell>
                <TableHead scope="row" className="w-full whitespace-normal">
                  <TermIndent depth={terms?.depth(entry.id) ?? 0}>
                    <a href={to}>{title}</a>
                    {entry.outdated && (
                      <Badge variant="outline" className="ml-2">
                        {l("entries.outdated")}
                      </Badge>
                    )}
                    <span className="block text-xs font-normal wrap-anywhere text-muted-foreground">
                      /{entry.slug}
                      {language && ` · ${languageName(language)}`}
                      {terms?.parent(entry.id) &&
                        ` · ${l("terms.childOf", { parent: terms.parent(entry.id) ?? "" })}`}
                    </span>
                  </TermIndent>
                </TableHead>
                <TableCell>
                  <Status name={name} acts={acts} {...props} entry={entry} />
                </TableCell>
                <TableCell className="whitespace-nowrap">
                  {terms ? (
                    <Used count={terms.usage.get(entry.id)} />
                  ) : (
                    <When at={entry.updated_at} now={now} />
                  )}
                </TableCell>
                <TableCell className="text-right">
                  <RowMenu name={name} acts={acts} {...props} entry={entry} />
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </TableCard>
  );
}
