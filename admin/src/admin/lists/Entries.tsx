import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { EllipsisIcon, Trash2Icon } from "lucide-react";
import { Table, TableHeader, TableRow, TableHead, TableBody, TableCell } from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { buttonVariants } from "@/components/ui/button-variants";
import { lazy, Suspense, useState } from "react";
import { collectionPath, request, type Collection, type Entry } from "../api";
import { useLoad, type Loaded } from "../load";
import { href } from "../router";
import { shapeOf, type EntryShape, type Model } from "../model";
import { StatusBadge } from "../StatusBadge";
import { EmptyState, Pending, Problems, TableCard } from "../ui";
import { l } from "./words";
import { nameOf } from "./name";
import { pageOf } from "./entries-page";
import { PageHead } from "./PageHead";

const NewEntry = lazy(() => import("../NewEntry"));
const TrashDialog = lazy(() => import("../entry/TrashDialog"));
const Order = lazy(() => import("./Order"));
const TermFilter = lazy(() => import("./TermFilter"));

export type Listing = {
  collection: Collection;
  shape: EntryShape;
  entries: Entry[];
  next?: string;
  // The terms the list is narrowed to, as the server's filter (F-CONT-06).
  filter?: string;
};
async function listingOf(handle: string): Promise<Listing> {
  const collection = await request<Collection>("GET", collectionPath(handle));
  const shape = shapeOf(collection.model as Model);
  const { entries, page } = await pageOf(collection, shape);
  return { collection, shape, entries, next: page.next };
}

type Doomed = { id: string; name: string };

// "2 hours ago" for a week, then the date; the full time is the tooltip.
const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ["day", 86_400_000],
  ["hour", 3_600_000],
  ["minute", 60_000],
];

function When({ at, now }: { at?: string; now: number }) {
  if (!at) return null;
  const date = new Date(at);
  const age = now - date.getTime();
  const [unit, size] = UNITS.find(([, size]) => age >= size) ?? (["minute", 60_000] as const);
  const text =
    age < 7 * 86_400_000
      ? new Intl.RelativeTimeFormat("en", { numeric: "auto" }).format(-Math.floor(age / size), unit)
      : new Intl.DateTimeFormat("en", { dateStyle: "medium" }).format(date);
  return (
    <time dateTime={at} title={date.toLocaleString("en")}>
      {text}
    </time>
  );
}

// The whole row opens the entry; what else can be done with it is behind its "more" button.
function EntryTable({
  listing,
  entries,
  onTrash,
}: {
  listing: Listing;
  entries: Entry[];
  onTrash: (entry: Doomed) => void;
}) {
  const { collection, shape } = listing;
  const [now] = useState(Date.now);
  return (
    <TableCard>
      <Table className="max-sm:[&_:is(th,td):nth-child(3)]:hidden">
        <TableHeader>
          <TableRow>
            <TableHead scope="col">{l("entries.title")}</TableHead>
            <TableHead scope="col">{l("entries.status")}</TableHead>
            <TableHead scope="col">{l("entries.updated")}</TableHead>
            {collection.can_delete && (
              <TableHead scope="col">
                <span className="sr-only">{l("entries.actions")}</span>
              </TableHead>
            )}
          </TableRow>
        </TableHeader>
        <TableBody>
          {entries.map((entry) => {
            const name = nameOf(shape, entry);
            return (
              <TableRow key={entry.id}>
                <TableHead scope="row">
                  <a href={href.entry(collection.handle, entry.id)}>{name}</a>
                  <span className="block text-xs font-normal text-muted-foreground">/{entry.slug}</span>
                </TableHead>
                <TableCell>
                  <StatusBadge status={entry.status} />
                  {entry.has_unpublished_changes && (
                    <span className="block text-xs font-normal text-muted-foreground">
                      {l("entries.online")}
                    </span>
                  )}
                </TableCell>
                <TableCell>
                  <When at={entry.updated_at} now={now} />
                </TableCell>
                {collection.can_delete && (
                  <TableCell className="w-px text-right">
                    <DropdownMenu>
                      <DropdownMenuTrigger
                        render={<Button variant="ghost" size="icon" className="relative" />}
                        aria-label={l("entries.menu", { entry: name })}
                      >
                        <EllipsisIcon />
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end" className="w-auto min-w-44">
                        <DropdownMenuItem
                          variant="destructive"
                          aria-label={l("entries.trashNamed", { entry: name })}
                          onClick={() => onTrash({ id: entry.id, name })}
                        >
                          <Trash2Icon />
                          {l("entries.trash")}
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </TableCell>
                )}
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </TableCard>
  );
}

// What is loaded, narrowed by a word and a status. The server filters by status once the API says how
// (ADR 0011); until then these only narrow the pages already here.
function Filters(props: {
  query: string;
  status: string;
  onQuery: (q: string) => void;
  onStatus: (s: string) => void;
}) {
  const tabs = [
    ["", "entries.all"],
    ["published", "entries.published"],
    ["draft", "entries.drafts"],
  ] as const;
  return (
    <div className="flex w-full flex-wrap items-center gap-3">
      <Input
        type="search"
        className="max-w-xs flex-1 basis-56"
        aria-label={l("entries.search")}
        placeholder={l("entries.search")}
        value={props.query}
        onChange={(e) => props.onQuery(e.target.value)}
      />
      <ToggleGroup
        variant="outline"
        aria-label={l("entries.filters")}
        value={[props.status]}
        onValueChange={(next) => next[0] !== undefined && props.onStatus(next[0] as string)}
      >
        {tabs.map(([value, label]) => (
          <ToggleGroupItem key={value} value={value}>
            {l(label)}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
    </div>
  );
}

function More({ listing, load }: { listing: Listing; load: Loaded<Listing> }) {
  const [error, setError] = useState<unknown>(null);
  if (!listing.next) return null;
  const more = () => {
    setError(null);
    pageOf(listing.collection, listing.shape, listing.next, listing.filter).then(
      ({ entries, page }) =>
        load.set({
          ...listing,
          entries: [...listing.entries, ...entries],
          next: page.next,
        }),
      setError,
    );
  };
  return (
    <>
      <Button variant="outline" type="button" onClick={more}>
        {l("entries.more")}
      </Button>
      <Problems error={error} />
    </>
  );
}

// What is loaded, narrowed by a word and a status.
const narrow = (listing: Listing, query: string, status: string) =>
  listing.entries.filter(
    (e) =>
      (!status || e.status === status) &&
      nameOf(listing.shape, e).toLowerCase().includes(query.toLowerCase()),
  );

function Body({ listing, load }: { listing: Listing; load: Loaded<Listing> }) {
  const { collection } = listing;
  const [doomed, setDoomed] = useState<Doomed | null>(null);
  const [deleted, setDeleted] = useState("");
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState("");
  const closed = (done: boolean) => {
    if (done) {
      load.set({
        ...listing,
        entries: listing.entries.filter((e) => e.id !== doomed?.id),
      });
      setDeleted(l("entries.deleted", { entry: doomed?.name ?? "" }));
    }
    setDoomed(null);
  };
  const shown = narrow(listing, query, status);
  return (
    <>
      <p role="status" className="text-xs text-muted-foreground">
        {deleted}
      </p>
      {listing.shape.fields.some((f) => f.type === "reference") &&
        (listing.entries.length > 0 || listing.filter) && (
          <Suspense fallback={null}>
            <TermFilter listing={listing} onPage={load.set} />
          </Suspense>
        )}
      {listing.entries.length === 0 && !listing.filter ? (
        <EmptyState>{l(collection.can_create ? "entries.empty" : "entries.emptyRead")}</EmptyState>
      ) : (
        <>
          {listing.entries.length > 7 && (
            <Filters query={query} status={status} onQuery={setQuery} onStatus={setStatus} />
          )}
          {shown.length === 0 ? (
            <EmptyState>{l("entries.none")}</EmptyState>
          ) : (
            <EntryTable listing={listing} entries={shown} onTrash={setDoomed} />
          )}
        </>
      )}
      {doomed && (
        <Suspense fallback={null}>
          <TrashDialog collection={collection.handle} entry={doomed} onClose={closed} />
        </Suspense>
      )}
      <More listing={listing} load={load} />
    </>
  );
}

export default function Entries({ collection, canModel }: { collection: string; canModel: boolean }) {
  const load = useLoad(collection, () => listingOf(collection));
  const [ordering, setOrdering] = useState(false);
  const listing = load.data;
  const closeOrder = (changed: boolean) => {
    setOrdering(false);
    if (changed) load.reload();
  };
  return (
    <>
      <PageHead
        title={listing?.collection.name ?? collection}
        hint={listing?.collection.url_pattern}
        count={
          listing &&
          l("entries.count", {
            count: `${listing.entries.length}${listing.next ? "+" : ""}`,
          })
        }
      >
        {listing?.collection.can_reorder && !ordering && (
          <Button variant="outline" type="button" onClick={() => setOrdering(true)}>
            {l("entries.order")}
          </Button>
        )}
        {canModel && (
          <a href={href.fields(collection)} className={buttonVariants({ variant: "outline" })}>
            {l("entries.fields")}
          </a>
        )}
        {listing?.collection.can_create && (
          <Suspense fallback={null}>
            <NewEntry key={collection} listing={listing} />
          </Suspense>
        )}
      </PageHead>
      {!listing ? (
        <Pending load={load} />
      ) : ordering ? (
        <Suspense fallback={null}>
          <Order collection={listing.collection} shape={listing.shape} onClose={closeOrder} />
        </Suspense>
      ) : (
        <Body key={collection} listing={listing} load={load} />
      )}
    </>
  );
}
