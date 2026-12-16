import { Card, CardHeader } from "@/components/ui/card";
import type { ReactNode } from "react";
import { buttonVariants } from "@/components/ui/button-variants";
import { collectionPath, request, type Collection, type Entry, type Session } from "../api";
import { useLoad } from "../load";
import { m } from "../messages";
import { shapeOf, type Model } from "../model";
import { href } from "../router";
import { StatusBadge } from "../StatusBadge";
import { EmptyState, Pending } from "../ui";
import { nameOf } from "./name";
import { l } from "./words";
import { PageHead } from "./PageHead";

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
    <ul className="flex flex-col divide-y">
      {items.map(({ collection, entry, name }) => (
        <li key={`${collection.handle}/${entry.id}`} className="relative flex items-center gap-3 px-4 py-2.5">
          <span className="min-w-0 flex-1">
            <a
              href={href.entry(collection.handle, entry.id)}
              className="block font-medium text-foreground no-underline after:absolute after:inset-0"
            >
              {name}
            </a>
            <span className="block text-xs text-muted-foreground">{collection.name}</span>
          </span>
          <StatusBadge status={entry.status} />
        </li>
      ))}
    </ul>
  );
}

function Panel({ id, title, children }: { id: string; title: string; children: ReactNode }) {
  return (
    <section aria-labelledby={id}>
      <Card className="gap-3 pb-1">
        <CardHeader>
          <h2 id={id} className="text-base font-semibold">
            {title}
          </h2>
        </CardHeader>
        {children}
      </Card>
    </section>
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
          <a href={href.newCollection} className={buttonVariants()}>
            {m("collections.new")}
          </a>
        )}
      </PageHead>
      {!recent ? (
        <Pending load={load} />
      ) : recent.length === 0 ? (
        <EmptyState>{l("home.empty")}</EmptyState>
      ) : (
        <div className="grid w-full items-start gap-6 lg:grid-cols-2">
          <Panel id="home-recent" title={l("home.recent")}>
            <List items={recent.slice(0, 8)} />
          </Panel>
          <Panel id="home-review" title={l("home.review")}>
            {recent.some((r) => r.entry.status === "in_review") ? (
              <List items={recent.filter((r) => r.entry.status === "in_review")} />
            ) : (
              <p className="px-4 pb-3 text-sm text-muted-foreground">{l("home.noReview")}</p>
            )}
          </Panel>
        </div>
      )}
      <nav aria-label={l("home.links")} className="flex flex-wrap gap-2">
        <a href={href.collections} className={buttonVariants({ variant: "outline" })}>
          {m("nav.collections")}
        </a>
        {may.read_media && (
          <a href={href.media} className={buttonVariants({ variant: "outline" })}>
            {m("nav.media")}
          </a>
        )}
      </nav>
    </>
  );
}
