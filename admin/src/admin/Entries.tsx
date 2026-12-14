import { lazy, Suspense, useState } from "react";
import { collectionPath, request, type Collection, type Entry } from "./api";
import { useLoad, type Loaded } from "./load";
import { m } from "./messages";
import { href } from "./router";
import { shapeOf, type EntryShape, type Model } from "./model";
import { StatusBadge } from "./StatusBadge";
import { Heading, Pending, Problems } from "./ui";

const NewEntry = lazy(() => import("./NewEntry"));
const TrashDialog = lazy(() => import("./entry/TrashDialog"));

const PAGE_SIZE = 20;

export type Listing = { collection: Collection; shape: EntryShape; entries: Entry[]; next?: string };
type Page = { entries: Entry[]; page: { next?: string } };

function pageOf(handle: string, shape: EntryShape, after?: string): Promise<Page> {
  const fields = ["slug", "status", "updated_at", ...(shape.title ? ["title"] : [])];
  const query = new URLSearchParams({
    fields: fields.join(","),
    sort: "-updated_at",
    "page[size]": String(PAGE_SIZE),
    ...(after ? { "page[after]": after } : {}),
  });
  return request<Page>("GET", `${collectionPath(handle)}/entries?${query}`);
}

async function listingOf(handle: string): Promise<Listing> {
  const collection = await request<Collection>("GET", collectionPath(handle));
  const shape = shapeOf(collection.model as Model);
  const { entries, page } = await pageOf(handle, shape);
  return { collection, shape, entries, next: page.next };
}

type Doomed = { id: string; name: string };

function EntryTable({ listing, onTrash }: { listing: Listing; onTrash: (entry: Doomed) => void }) {
  const { collection, shape } = listing;
  const nameOf = (entry: Entry) =>
    String((shape.title && entry.data?.[shape.title.key]) || entry.slug || m("entries.untitled"));
  const date = new Intl.DateTimeFormat("en", { dateStyle: "medium", timeStyle: "short" });
  return (
    <div className="admin-table-scroll">
      <table className="admin-table">
        <thead>
          <tr>
            <th scope="col">{m("entries.title")}</th>
            <th scope="col">{m("entries.status")}</th>
            <th scope="col">{m("entries.updated")}</th>
            {collection.can_delete && <th scope="col">{m("entries.actions")}</th>}
          </tr>
        </thead>
        <tbody>
          {listing.entries.map((entry) => (
            <tr key={entry.id}>
              <th scope="row">
                <a href={href.entry(collection.handle, entry.id)}>{nameOf(entry)}</a>
                <span className="admin-data">{entry.slug}</span>
              </th>
              <td>
                <StatusBadge status={entry.status} />
                {entry.has_unpublished_changes && <span className="admin-data">{m("entries.online")}</span>}
              </td>
              <td>{entry.updated_at && date.format(new Date(entry.updated_at))}</td>
              {collection.can_delete && (
                <td>
                  <button
                    type="button"
                    className="admin-button"
                    aria-label={m("entries.trashNamed", { entry: nameOf(entry) })}
                    onClick={() => onTrash({ id: entry.id, name: nameOf(entry) })}
                  >
                    {m("entries.trash")}
                  </button>
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function More({ listing, load }: { listing: Listing; load: Loaded<Listing> }) {
  const [error, setError] = useState<unknown>(null);
  if (!listing.next) return null;
  const more = () => {
    setError(null);
    pageOf(listing.collection.handle, listing.shape, listing.next).then(
      ({ entries, page }) =>
        load.set({ ...listing, entries: [...listing.entries, ...entries], next: page.next }),
      setError,
    );
  };
  return (
    <>
      <button type="button" className="admin-button" onClick={more}>
        {m("entries.more")}
      </button>
      <Problems error={error} />
    </>
  );
}

export function Entries({ collection, canModel }: { collection: string; canModel: boolean }) {
  const load = useLoad(collection, () => listingOf(collection));
  const listing = load.data;
  const [doomed, setDoomed] = useState<Doomed | null>(null);
  const closed = (deleted: boolean) => {
    if (deleted && listing) {
      load.set({ ...listing, entries: listing.entries.filter((e) => e.id !== doomed?.id) });
    }
    setDoomed(null);
  };
  return (
    <>
      <div className="admin-head">
        <Heading>{listing?.collection.name ?? collection}</Heading>
        {canModel && (
          <a href={href.fields(collection)} className="admin-button">
            {m("entries.fields")}
          </a>
        )}
      </div>
      {!listing ? (
        <Pending load={load} />
      ) : (
        <>
          {listing.collection.can_create && (
            <Suspense fallback={null}>
              <NewEntry key={collection} listing={listing} />
            </Suspense>
          )}
          {listing.entries.length === 0 ? (
            <p className="admin-empty">{m("entries.empty")}</p>
          ) : (
            <EntryTable listing={listing} onTrash={setDoomed} />
          )}
          {doomed && (
            <Suspense fallback={null}>
              <TrashDialog collection={collection} entry={doomed} onClose={closed} />
            </Suspense>
          )}
          <More listing={listing} load={load} />
        </>
      )}
    </>
  );
}
