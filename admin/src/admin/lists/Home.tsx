import { Card, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { buttonVariants } from "@/components/ui/button-variants";
import { PlusIcon, TagsIcon } from "lucide-react";
import { useState, type ReactNode } from "react";
import type { Collection, Session } from "../api";
import { useLoad } from "../load";
import { m } from "../messages";
import { goAndFocus } from "../open-screen";
import { href } from "../router";
import { StatusBadge } from "../StatusBadge";
import { EmptyState, Pending } from "../ui";
import { PageHead } from "./PageHead";
import { latest, shapedCollections, termCollections, type Recent } from "./recent";
import { When } from "./When";
import { l, type ListKey } from "./words";

// The landing screen (ADR 0089): start a new entry, pick up where the work was left, and see what waits.
// The server narrows each panel, so none of them misses an entry for being older than the latest ones.

type Work = {
  collections: Collection[];
  // The classifications: not work in progress, but terms that content points to.
  terms: Collection[];
  recent: Recent[];
  drafts: Recent[];
  review: Recent[];
  scheduled: Recent[];
};

async function workOf(): Promise<Work> {
  const [shaped, terms] = await Promise.all([shapedCollections(), termCollections()]);
  // Each panel asks for its own: many newer drafts must not hide an old review.
  const [recent, drafts, review, scheduled] = await Promise.all([
    latest(shaped, 6),
    latest(shaped, 6, { status: "draft" }),
    latest(shaped, 6, { status: "in_review" }),
    latest(shaped, 6, { status: "scheduled" }),
  ]);
  return { collections: shaped.map((s) => s.collection), terms, recent, drafts, review, scheduled };
}

function List({ items }: { items: Recent[] }) {
  const [now] = useState(Date.now);
  return (
    <ul className="flex flex-col divide-y">
      {items.map(({ collection, entry, name }) => (
        <li
          key={`${collection.handle}/${entry.id}`}
          className="relative flex items-center gap-3 px-4 py-2.5 hover:bg-muted"
        >
          <span className="min-w-0 flex-1">
            <a
              href={href.entry(collection.handle, entry.id)}
              className="block truncate font-medium text-foreground no-underline after:absolute after:inset-0"
            >
              {name}
            </a>
            <span className="block text-xs text-muted-foreground">
              {collection.name} · <When at={entry.updated_at} now={now} />
            </span>
          </span>
          <StatusBadge status={entry.status} />
        </li>
      ))}
    </ul>
  );
}

function Panel({ id, title, children }: { id: ListKey; title: ListKey; children: ReactNode }) {
  return (
    <section aria-labelledby={id} data-panel={id} className="min-w-0">
      <Card className="gap-2 pb-1">
        <CardHeader>
          <h2 id={id} className="text-base font-semibold">
            {l(title)}
          </h2>
        </CardHeader>
        {children}
      </Card>
    </section>
  );
}

const Nothing = ({ text }: { text: ListKey }) => (
  <p className="px-4 pb-3 text-sm text-muted-foreground">{l(text)}</p>
);

// One button per collection one may write in: the collection's list, with its new entry dialog open.
function QuickCreate({ collections }: { collections: Collection[] }) {
  const open = collections.filter((c) => c.can_create).slice(0, 4);
  if (open.length === 0) return null;
  return (
    <div role="group" aria-label={l("home.create")} className="admin-quick">
      {open.map((c) => (
        <Button
          key={c.handle}
          type="button"
          variant="outline"
          onClick={() => goAndFocus(href.entries(c.handle), "[data-open]")}
        >
          <PlusIcon aria-hidden="true" />
          {l("home.newIn", { name: c.name })}
        </Button>
      ))}
    </div>
  );
}

// One button per classification one may add to: its terms, with the form that adds one in reach.
function QuickTerms({ collections }: { collections: Collection[] }) {
  const open = collections.filter((c) => c.can_create).slice(0, 4);
  if (open.length === 0) return null;
  return (
    <div role="group" aria-label={l("collections.classifications")} className="admin-quick -mt-2">
      {open.map((c) => (
        <Button
          key={c.handle}
          type="button"
          variant="outline"
          onClick={() => goAndFocus(href.entries(c.handle), "[data-open]")}
        >
          <TagsIcon aria-hidden="true" />
          {l("terms.newIn", { name: c.name })}
        </Button>
      ))}
    </div>
  );
}

function FirstSteps() {
  return (
    <div className="admin-empty flex flex-col rounded-lg">
      <p className="font-semibold">{l("home.first")}</p>
      <ol className="grid list-decimal gap-1 pl-5 text-muted-foreground">
        <li>{l("home.step.collection")}</li>
        <li>{l("home.step.entry")}</li>
        <li>{l("home.step.publish")}</li>
      </ol>
      <a href={href.newCollection} className={buttonVariants({ className: "self-start" })}>
        {m("collections.new")}
      </a>
    </div>
  );
}

function Panels({ recent, drafts, review, scheduled }: Work) {
  return (
    <div className="grid w-full items-start gap-6 lg:grid-cols-[3fr_2fr]">
      <Panel id="home.recent" title="home.recent">
        <List items={recent} />
      </Panel>
      <div className="flex min-w-0 flex-col gap-6">
        <Panel id="home.review" title="home.review">
          {review.length ? <List items={review} /> : <Nothing text="home.noReview" />}
        </Panel>
        <Panel id="home.drafts" title="home.drafts">
          {drafts.length ? <List items={drafts} /> : <Nothing text="home.noDrafts" />}
        </Panel>
        {scheduled.length > 0 && (
          <Panel id="home.scheduled" title="home.scheduled">
            <List items={scheduled} />
          </Panel>
        )}
      </div>
    </div>
  );
}

// An account made without a name has its email for one: the greeting keeps what precedes the @.
const greeting = (hour = new Date().getHours()): ListKey =>
  hour < 12 ? "home.morning" : hour < 18 ? "home.afternoon" : "home.evening";

export default function Home({ session }: { session: Session }) {
  const load = useLoad("home", workOf);
  const work = load.data;
  const manage = session.permissions.manage_schema;
  return (
    <>
      <PageHead
        title={l("home.title")}
        hint={l(greeting(), { name: session.user.name.split("@")[0] ?? "" })}
      />
      {!work ? (
        <Pending load={load} />
      ) : work.collections.length + work.terms.length === 0 ? (
        manage ? (
          <FirstSteps />
        ) : (
          <EmptyState>{l("home.empty")}</EmptyState>
        )
      ) : (
        <>
          <QuickCreate collections={work.collections} />
          <QuickTerms collections={work.terms} />
          {work.recent.length > 0 && <Panels {...work} />}
        </>
      )}
    </>
  );
}
