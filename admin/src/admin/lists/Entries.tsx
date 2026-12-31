import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { buttonVariants } from "@/components/ui/button-variants";
import { lazy, Suspense, useEffect, useEffectEvent, useState } from "react";
import { collectionPath, request, type Collection, type Entry } from "../api";
import { confirmAction } from "../confirm";
import { useLoad } from "../load";
import { shapeOf, type EntryShape, type Model } from "../model";
import { notify } from "../notify";
import { goAndFocus } from "../open-screen";
import { href } from "../router";
import { EmptyState, Loading, Pending, Problems } from "../ui";
import { a, type ActionKey } from "./action-words";
import { perform, undoes, type Act, type Outcome } from "./actions";
import { pageOf, type Page } from "./entries-page";
import EntryTable from "./EntryTable";
import Filters from "./Filters";
import { EVERYTHING, filterOf, lastView, rememberView, sameView, type View } from "./list-view";
import { nameOf } from "./name";
import { isMultilingual, useLocales } from "../languages/locales";
import { PageHead } from "./PageHead";
import { useTermsView } from "./term-rows";
import { isTerms } from "./terms";
import { l } from "./words";

const NewEntry = lazy(() => import("../NewEntry"));
const TrashDialog = lazy(() => import("../entry/TrashDialog"));
const Order = lazy(() => import("./Order"));
const LanguageFilter = lazy(() => import("./LanguageFilter"));
const TermFilter = lazy(() => import("./TermFilter"));
const BulkBar = lazy(() => import("./BulkBar"));
const QuickEdit = lazy(() => import("./QuickEdit"));
const TermAdd = lazy(() => import("./TermAdd"));

export type Listing = { collection: Collection; shape: EntryShape };

async function listingOf(handle: string): Promise<Listing> {
  const collection = await request<Collection>("GET", collectionPath(handle));
  return { collection, shape: shapeOf(collection.model as Model) };
}

type Rows = { entries: Entry[]; next?: string };

// The entries of the view, asked for again when the view changes, after a pause while a word is typed.
// The rows already there stay until the new ones arrive.
function useRows({ collection, shape }: Listing, view: View) {
  const [rows, setRows] = useState<Rows>();
  const [error, setError] = useState<unknown>(null);
  const [asked, setAsked] = useState(0);
  const query = {
    filter: filterOf(view, shape),
    sort: view.sort || undefined,
  };
  const ask = useEffectEvent((current: () => boolean) =>
    pageOf(collection, shape, query).then(
      ({ entries, page }) => {
        if (!current()) return;
        setError(null);
        setRows({ entries, next: page.next });
      },
      (failure) => current() && setError(failure),
    ),
  );
  const key = JSON.stringify(query);
  useEffect(() => {
    let current = true;
    const timer = setTimeout(() => void ask(() => current), view.query ? 200 : 0);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [key, asked, view.query]);
  const reload = () => setAsked((n) => n + 1);
  useEffect(() => {
    window.addEventListener("rubrel:entries-changed", reload);
    return () => window.removeEventListener("rubrel:entries-changed", reload);
  }, []);
  const more = () =>
    pageOf(collection, shape, { ...query, after: rows?.next }).then(
      ({ entries, page }: Page) =>
        setRows((now) => ({ entries: [...(now?.entries ?? []), ...entries], next: page.next })),
      setError,
    );
  return { rows, error, reload, more };
}

// One entry is called by its name, several by their number.
const whatOf = (shape: EntryShape, entries: Entry[]) =>
  entries.length === 1 && entries[0]
    ? nameOf(shape, entries[0])
    : a("count.entries", { count: entries.length });

const ASKED: Partial<Record<Act, ActionKey>> = {
  publish: "ask.publish",
  unpublish: "ask.unpublish",
  delete: "ask.delete",
};

// How many are shown, and that more follow.
const countOf = ({ entries, next }: Rows, terms: boolean) =>
  entries.length === 1 && !next
    ? l(terms ? "terms.one" : "entries.one")
    : l(terms ? "terms.count" : "entries.count", { count: `${entries.length}${next ? "+" : ""}` });

// A short list needs no sifting; a narrowed one keeps the means to widen it.
const sifted = ({ entries, next }: Rows, view: View) =>
  entries.length > 7 || !!next || !sameView(view, EVERYTHING);

// The bar or the row that had the focus may be gone once a step is done: it goes back to the table, or to
// the screen's title, rather than to nowhere.
function settleFocus() {
  setTimeout(() => {
    if (document.activeElement !== document.body) return;
    const all = "[data-slot='table'] thead [role='checkbox']";
    const found = document.querySelector<HTMLElement>(all);
    (found ?? document.querySelector<HTMLElement>("[data-screen-title]"))?.focus();
  }, 300);
}

// Runs a step on some entries: asks first when it reaches the public or cannot be taken back, says what
// was done, offers to undo what can be, and keeps what was refused on the screen.
function useActions({ collection, shape }: Listing, reload: () => void) {
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<Outcome["failed"]>([]);
  const act = async (step: Act, entries: Entry[]) => {
    const what = whatOf(shape, entries);
    // Archiving something online takes it offline, and no undo brings it back as it was.
    const undo = undoes(step, entries);
    const question = ASKED[step] ?? (step === "archive" && !undo ? "ask.archive" : undefined);
    if (question && !(await confirmAction(a(question, { what })))) return false;
    setBusy(true);
    setFailed([]);
    const outcome = await perform(collection.handle, entries, step);
    setBusy(false);
    setFailed(outcome.failed);
    reload();
    settleFocus();
    if (outcome.done.length === 0) return true;
    const done = outcome.done.map(({ before }) => before);
    const back =
      undo &&
      (() =>
        void act(
          undo,
          outcome.done.map(({ before, after }) => after ?? before),
        ));
    void notify(a(`done.${step}`, { what: whatOf(shape, done) }), back);
    return true;
  };
  return { act, busy, failed };
}

function Refused({ shape, failed }: { shape: EntryShape; failed: Outcome["failed"] }) {
  if (failed.length === 0) return null;
  return (
    <Alert variant="destructive" className="w-full">
      <AlertDescription>
        <p>{a("failed", { count: failed.length })}</p>
        <ul className="list-disc pl-5">
          {failed.map(({ entry, message }) => (
            <li key={entry.id}>
              {nameOf(shape, entry)}: {message}
            </li>
          ))}
        </ul>
      </AlertDescription>
    </Alert>
  );
}

// The dialogs a row asks for, each a chunk fetched when first needed.
function RowDialogs(props: {
  listing: Listing;
  trashing: Entry | null;
  editing: Entry | null;
  onTrashed: (done: boolean) => void;
  onEdited: (saved?: Entry) => void;
}) {
  const { listing, trashing, editing } = props;
  const { collection, shape } = listing;
  return (
    <Suspense fallback={null}>
      {trashing && (
        <TrashDialog
          collection={collection.handle}
          entry={{ id: trashing.id, name: nameOf(shape, trashing) }}
          onClose={props.onTrashed}
        />
      )}
      {editing && (
        <QuickEdit
          collection={collection}
          shape={shape}
          entry={editing}
          name={nameOf(shape, editing)}
          onClose={props.onEdited}
        />
      )}
    </Suspense>
  );
}

// What comes before the table: the form that adds a term, the filters and the terms to filter by.
function Toolbar(props: {
  listing: Listing;
  rows: Rows;
  view: View;
  onView: (view: View) => void;
  terms?: ReturnType<typeof useTermsView>;
}) {
  const { listing, rows, view, onView, terms: termsView } = props;
  const { collection, shape } = listing;
  const entries = rows.entries;
  const show = onView;
  const locales = useLocales();
  return (
    <>
      {termsView && collection.can_create && (
        <Suspense fallback={null}>
          <TermAdd collection={collection} shape={shape} entries={entries} view={termsView} />
        </Suspense>
      )}
      {sifted(rows, view) && <Filters collection={collection} shape={shape} view={view} onView={show} />}
      {locales && isMultilingual(locales) && sifted(rows, view) && (
        <Suspense fallback={null}>
          <LanguageFilter
            locales={locales}
            chosen={view.locale}
            onChoose={(locale) => show({ ...view, locale })}
          />
        </Suspense>
      )}
      {!termsView && shape.fields.some((f) => f.type === "reference") && (
        <Suspense fallback={null}>
          <TermFilter
            collection={collection}
            chosen={view.terms}
            onChoose={(terms) => show({ ...view, terms })}
          />
        </Suspense>
      )}
    </>
  );
}

// A list with nothing in it: what to do first. For terms the form that adds one is right there.
function Nothing({ listing, terms }: { listing: Listing; terms?: ReturnType<typeof useTermsView> }) {
  const { collection, shape } = listing;
  if (!collection.can_create)
    return <EmptyState>{l(terms ? "terms.emptyRead" : "entries.emptyRead")}</EmptyState>;
  // Presses the button of the page's head, which owns the dialog, as soon as it is there.
  return (
    <>
      {terms && (
        <Suspense fallback={null}>
          <TermAdd collection={collection} shape={shape} entries={[]} view={terms} />
        </Suspense>
      )}
      <EmptyState
        action={
          <Button variant="outline" type="button" onClick={() => goAndFocus(location.hash, "[data-open]")}>
            {l(terms ? "terms.first" : "entries.first")}
          </Button>
        }
      >
        {l(terms ? "terms.empty" : "entries.empty")}
      </EmptyState>
    </>
  );
}

function Body({ listing }: { listing: Listing }) {
  const { collection, shape } = listing;
  const [view, setView] = useState(() => lastView(collection.handle));
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [trashing, setTrashing] = useState<Entry | null>(null);
  const [editing, setEditing] = useState<Entry | null>(null);
  const { rows, error, reload, more } = useRows(listing, view);
  const actions = useActions(listing, reload);
  const show = (next: View) => {
    setView(next);
    rememberView(collection.handle, next);
    setSelected(new Set());
  };
  const entries = rows?.entries ?? [];
  const termsView = useTermsView(collection, shape, entries);
  const ticked = entries.filter((e) => selected.has(e.id));
  const narrowed = !sameView({ ...view, sort: "" }, EVERYTHING);
  // One entry on its way to the trash is first shown where it is used (F-CONT-08).
  const onAct = (step: Act, entry: Entry) =>
    step === "delete" ? setTrashing(entry) : void actions.act(step, [entry]);
  const trashed = (done: boolean) => {
    if (done && trashing) {
      void notify(a("done.delete", { what: nameOf(shape, trashing) }));
      reload();
    }
    setTrashing(null);
  };
  if (!rows) return error ? <Problems error={error} /> : <Loading />;
  // Nothing was ever written here: say what to do, without filters over nothing.
  if (entries.length === 0 && !narrowed && !view.query) {
    return <Nothing listing={listing} terms={termsView} />;
  }
  return (
    <>
      <Toolbar listing={listing} rows={rows} view={view} onView={show} terms={termsView} />
      <Problems error={error} />
      <Refused shape={shape} failed={actions.failed} />
      <p className="text-xs text-muted-foreground">{countOf(rows, !!termsView)}</p>
      {entries.length === 0 ? (
        <EmptyState>{l(termsView ? "terms.none" : "entries.none")}</EmptyState>
      ) : (
        <div
          className="w-full"
          onKeyDown={(e) => e.key === "Escape" && selected.size > 0 && setSelected(new Set())}
        >
          <EntryTable
            collection={collection}
            shape={shape}
            entries={entries}
            selected={selected}
            onSelect={setSelected}
            onAct={onAct}
            onQuickEdit={setEditing}
            terms={termsView}
          />
        </div>
      )}
      {rows.next && (
        <Button variant="outline" type="button" onClick={() => void more()}>
          {l("entries.more")}
        </Button>
      )}
      <Suspense fallback={null}>
        {ticked.length > 0 && (
          <BulkBar
            collection={collection}
            entries={ticked}
            busy={actions.busy}
            onClear={() => setSelected(new Set())}
            onAct={(step, fitting) =>
              void actions.act(step, fitting).then((ran) => ran && setSelected(new Set()))
            }
          />
        )}
      </Suspense>
      <RowDialogs
        listing={listing}
        trashing={trashing}
        editing={editing}
        onTrashed={trashed}
        onEdited={(saved) => {
          setEditing(null);
          if (saved) reload();
        }}
      />
    </>
  );
}

const hintOf = (c?: Collection) =>
  c && isTerms(c) ? l(c.sort === "tree" ? "terms.hint.tree" : "terms.hint.flat") : c?.url_pattern;

// The form comes with the list: the focus waits for it when the button is pressed before it is there.
function focusTermForm() {
  const focus = () => {
    const found = document.querySelector<HTMLElement>("[data-term-name]");
    found?.focus();
    return !!found;
  };
  if (focus()) return;
  const watch = new MutationObserver(() => focus() && watch.disconnect());
  watch.observe(document.body, { childList: true, subtree: true });
  setTimeout(() => watch.disconnect(), 5000);
}

export default function Entries({ collection, canModel }: { collection: string; canModel: boolean }) {
  const load = useLoad(collection, () => listingOf(collection));
  const [ordering, setOrdering] = useState(false);
  // A reorder changes what the list shows: it starts afresh after one.
  const [version, setVersion] = useState(0);
  const listing = load.data;
  const closeOrder = (changed: boolean) => {
    setOrdering(false);
    if (changed) setVersion(version + 1);
  };
  return (
    <>
      <PageHead title={listing?.collection.name ?? collection} hint={hintOf(listing?.collection)}>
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
        {listing?.collection.can_create &&
          (isTerms(listing.collection) ? (
            // A term is added in the form on the page: its button takes the focus there.
            <Button type="button" data-open onClick={focusTermForm}>
              {l("terms.new")}
            </Button>
          ) : (
            <Suspense fallback={null}>
              <NewEntry key={collection} listing={listing} />
            </Suspense>
          ))}
      </PageHead>
      {!listing ? (
        <Pending load={load} />
      ) : ordering ? (
        <Suspense fallback={null}>
          <Order collection={listing.collection} shape={listing.shape} onClose={closeOrder} />
        </Suspense>
      ) : (
        <Body key={`${collection}:${version}`} listing={listing} />
      )}
    </>
  );
}
