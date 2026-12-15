import { collectionPath, request, type Collection, type Entry, type Session } from "../api";
import { useLoad } from "../load";
import { m } from "../messages";
import { shapeOf, type Model } from "../model";
import { href } from "../router";
import { StatusBadge } from "../StatusBadge";
import { Pending } from "../ui";
import { nameOf } from "./name";
import { l } from "./words";
import { PageHead } from "./PageHead";
import "./table.css";

// The landing screen: the latest entries of the first collections, those waiting for a review, and the
// places one goes next. It asks the API the same questions the lists do (ADR 0060).

type Recent = { collection: Collection; entry: Entry; name: string };

async function recentOf(): Promise<Recent[]> {
  const { collections } = await request<{ collections: Collection[] }>("GET", "/collections");
  const found = await Promise.all(
    collections
      .filter((c) => !c.kind)
      .slice(0, 6)
      .map(async (c) => {
        const collection = await request<Collection>("GET", collectionPath(c.handle));
        const shape = shapeOf(collection.model as Model);
        const query = new URLSearchParams({
          fields: ["slug", "status", "updated_at", ...(shape.title ? ["title"] : [])].join(","),
          sort: "-updated_at",
          "page[size]": "5",
        });
        const { entries } = await request<{ entries: Entry[] }>(
          "GET",
          `${collectionPath(c.handle)}/entries?${query}`,
        );
        return entries.map((entry) => ({ collection, entry, name: nameOf(shape, entry) }));
      }),
  );
  return found.flat().sort((a, b) => (b.entry.updated_at ?? "").localeCompare(a.entry.updated_at ?? ""));
}

function List({ items }: { items: Recent[] }) {
  return (
    <ul className="admin-list">
      {items.map(({ collection, entry, name }) => (
        <li key={`${collection.handle}/${entry.id}`}>
          <a href={href.entry(collection.handle, entry.id)}>{name}</a>
          <span className="admin-path">{collection.name}</span>
          <StatusBadge status={entry.status} />
        </li>
      ))}
    </ul>
  );
}

export default function Home({ session }: { session: Session }) {
  const may = session.permissions;
  const load = useLoad("home", recentOf);
  const recent = load.data;
  return (
    <>
      <PageHead title={l("home.title")} hint={l("home.hint")}>
        {may.manage_schema && (
          <a href={href.newCollection} className="admin-button admin-primary">
            {m("collections.new")}
          </a>
        )}
      </PageHead>
      {!recent ? (
        <Pending load={load} />
      ) : recent.length === 0 ? (
        <p className="admin-empty">{l("home.empty")}</p>
      ) : (
        <div className="admin-columns">
          <section aria-labelledby="home-recent">
            <h2 id="home-recent">{l("home.recent")}</h2>
            <List items={recent.slice(0, 8)} />
          </section>
          <section aria-labelledby="home-review">
            <h2 id="home-review">{l("home.review")}</h2>
            {recent.some((r) => r.entry.status === "in_review") ? (
              <List items={recent.filter((r) => r.entry.status === "in_review")} />
            ) : (
              <p className="admin-help">{l("home.noReview")}</p>
            )}
          </section>
        </div>
      )}
      <nav aria-label={l("home.links")} className="admin-actions">
        <a href={href.collections} className="admin-button">
          {m("nav.collections")}
        </a>
        {may.read_media && (
          <a href={href.media} className="admin-button">
            {m("nav.media")}
          </a>
        )}
      </nav>
    </>
  );
}
