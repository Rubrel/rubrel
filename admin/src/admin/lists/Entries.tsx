import { lazy, Suspense, useState } from "react";
import { collectionPath, request, type Collection, type Entry } from "../api";
import { useLoad, type Loaded } from "../load";
import { href } from "../router";
import { shapeOf, type EntryShape, type Model } from "../model";
import { StatusBadge } from "../StatusBadge";
import { Pending, Problems } from "../ui";
import { l } from "./words";
import { nameOf } from "./name";
import { pageOf } from "./entries-page";
import { PageHead } from "./PageHead";
import "./table.css";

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
    <div className="admin-table-scroll">
      <table className="admin-table admin-entries">
        <thead>
          <tr>
            <th scope="col">{l("entries.title")}</th>
            <th scope="col">{l("entries.status")}</th>
            <th scope="col">{l("entries.updated")}</th>
            {collection.can_delete && (
              <th scope="col">
                <span className="admin-hidden">{l("entries.actions")}</span>
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {entries.map((entry) => {
            const name = nameOf(shape, entry);
            return (
              <tr key={entry.id}>
                <th scope="row">
                  <a href={href.entry(collection.handle, entry.id)}>{name}</a>
                  <span className="admin-path">/{entry.slug}</span>
                </th>
                <td>
                  <StatusBadge status={entry.status} />
                  {entry.has_unpublished_changes && <span className="admin-path">{l("entries.online")}</span>}
                </td>
                <td>
                  <When at={entry.updated_at} now={now} />
                </td>
                {collection.can_delete && (
                  <td className="admin-cell-end">
                    <button
                      type="button"
                      className="admin-button admin-more"
                      popoverTarget={`more-${entry.id}`}
                      aria-label={l("entries.menu", { entry: name })}
                      style={{ anchorName: `--more-${entry.id}` }}
                    >
                      ⋯
                    </button>
                    <div
                      id={`more-${entry.id}`}
                      popover="auto"
                      className="admin-popover"
                      style={{ positionAnchor: `--more-${entry.id}` }}
                    >
                      <button
                        type="button"
                        className="admin-button"
                        aria-label={l("entries.trashNamed", { entry: name })}
                        onClick={() => {
                          document.getElementById(`more-${entry.id}`)?.hidePopover();
                          onTrash({ id: entry.id, name });
                        }}
                      >
                        {l("entries.trash")}
                      </button>
                    </div>
                  </td>
                )}
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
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
    <div className="admin-find">
      <input
        type="search"
        className="admin-input"
        aria-label={l("entries.search")}
        placeholder={l("entries.search")}
        value={props.query}
        onChange={(e) => props.onQuery(e.target.value)}
      />
      <div role="group" aria-label={l("entries.filters")} className="admin-tabs">
        {tabs.map(([value, label]) => (
          <button
            key={value}
            type="button"
            className="admin-button"
            aria-pressed={props.status === value}
            onClick={() => props.onStatus(value)}
          >
            {l(label)}
          </button>
        ))}
      </div>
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
      <button type="button" className="admin-button" onClick={more}>
        {l("entries.more")}
      </button>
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
      <p role="status" className="admin-help">
        {deleted}
      </p>
      {listing.shape.fields.some((f) => f.type === "reference") &&
        (listing.entries.length > 0 || listing.filter) && (
          <Suspense fallback={null}>
            <TermFilter listing={listing} onPage={load.set} />
          </Suspense>
        )}
      {listing.entries.length === 0 && !listing.filter ? (
        <p className="admin-empty">{l(collection.can_create ? "entries.empty" : "entries.emptyRead")}</p>
      ) : (
        <>
          {listing.entries.length > 7 && (
            <Filters query={query} status={status} onQuery={setQuery} onStatus={setStatus} />
          )}
          {shown.length === 0 ? (
            <p className="admin-empty">{l("entries.none")}</p>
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
          <button type="button" className="admin-button" onClick={() => setOrdering(true)}>
            {l("entries.order")}
          </button>
        )}
        {canModel && (
          <a href={href.fields(collection)} className="admin-button">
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
