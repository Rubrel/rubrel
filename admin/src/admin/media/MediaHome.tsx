import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { useState, type FormEvent } from "react";
import { useLoad } from "../load";
import { go, href } from "../router";
import { Heading, Labelled, Problems, TextField } from "../ui";
import { isNarrowed, listAssets, type AssetQuery } from "./api";
import { createSearch, deleteSearch, listLibraries, listSearches, type Search } from "./libraries-api";
import { lm } from "./library-messages";
import { MediaBrowser } from "./MediaBrowser";
import { mm } from "./media-messages";

// Spec: F-MED-02, F-MED-05, F-MED-06, ADR-0090: the media screen with its library, its smart
// collections and the warning about rights that are ending, around the browser.

// A warning shown on the screen itself: the alert also goes to webhooks and the audit log.
function Expiring({ onShow }: { onShow: () => void }) {
  const { data } = useLoad("expiring", () => listAssets({ expiring: true }));
  const count = data?.assets.length;
  if (!count) return null;
  return (
    <Alert className="w-full max-w-xl">
      <AlertDescription>
        <p>{lm(data.page.next ? "library.expiring.more" : "library.expiring", { count })}</p>
        <Button variant="outline" type="button" onClick={onShow}>
          {lm("library.expiring.show")}
        </Button>
      </AlertDescription>
    </Alert>
  );
}

function Select(props: {
  label: string;
  value: string;
  none: string;
  options: [string, string][];
  onValue: (value: string) => void;
}) {
  return (
    <Labelled label={props.label}>
      {(control) => (
        <NativeSelect {...control} value={props.value} onChange={(e) => props.onValue(e.target.value)}>
          <NativeSelectOption value="">{props.none}</NativeSelectOption>
          {props.options.map(([value, label]) => (
            <NativeSelectOption key={value} value={value}>
              {label}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      )}
    </Labelled>
  );
}

// Keeps the filters of the browser under a name, or forgets the collection shown.
function SaveSearch(props: {
  query: AssetQuery;
  shown?: Search;
  onSaved: (search: Search) => void;
  onDeleted: () => void;
}) {
  const [name, setName] = useState("");
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const run = <T,>(change: Promise<T>, then: (result: T) => void) => {
    setError(null);
    setSaved(false);
    change.then(then, setError);
  };
  const save = (event: FormEvent) => {
    event.preventDefault();
    const { q, kind, library, expiring, duplicates } = props.query;
    const filter = { q, kind: kind || undefined, library, expiring, duplicates };
    run(createSearch(name, filter), (search) => {
      setName("");
      setSaved(true);
      props.onSaved(search);
    });
  };
  return (
    <form onSubmit={save} className="flex flex-wrap items-end gap-2">
      <TextField label={lm("collection.name")} required maxLength={100} value={name} onValue={setName} />
      <Button variant="outline" type="submit">
        {lm("collection.save")}
      </Button>
      {props.shown && (
        <Button
          variant="outline"
          type="button"
          onClick={() => run(deleteSearch(props.shown?.id ?? ""), props.onDeleted)}
        >
          {lm("collection.delete")}
        </Button>
      )}
      <p role="status" className="text-xs text-muted-foreground">
        {saved && lm("collection.saved")}
      </p>
      <Problems error={error} />
    </form>
  );
}

export default function MediaHome() {
  const libraries = useLoad("libraries", listLibraries);
  const searches = useLoad("searches", listSearches);
  const [query, setQuery] = useState<AssetQuery>({});
  // What the browser starts from: it is mounted again when a library or a collection is chosen.
  const [start, setStart] = useState<{ query: AssetQuery; collection: string; at: number }>({
    query: {},
    collection: "",
    at: 0,
  });
  const show = (next: AssetQuery, collection = "") => setStart({ query: next, collection, at: start.at + 1 });
  const all = libraries.data?.libraries ?? [];
  const saved = searches.data?.searches ?? [];
  const shown = saved.find((search) => search.id === start.collection);
  const chosen = all.find((library) => library.handle === query.library);
  return (
    <>
      <Heading>{mm("media.title")}</Heading>
      <Expiring onShow={() => show({ expiring: true })} />
      <div className="flex w-full flex-wrap items-end gap-3">
        {all.length > 1 && (
          <Select
            label={lm("library.label")}
            none={lm("library.all")}
            value={query.library ?? ""}
            options={all.map((library) => [library.handle, library.name])}
            onValue={(library) => show({ ...query, library: library || undefined })}
          />
        )}
        {saved.length > 0 && (
          <Select
            label={lm("collection.label")}
            none={lm("collection.none")}
            value={start.collection}
            options={saved.map((search) => [search.id, search.name])}
            onValue={(id) => show(saved.find((search) => search.id === id)?.filter ?? {}, id)}
          />
        )}
        {libraries.data?.can_manage && <a href={href.asset("libraries")}>{lm("library.manage")}</a>}
      </div>
      {all.length > 1 && (
        <p className="text-xs text-muted-foreground">
          {chosen ? lm("library.upload", { name: chosen.name }) : lm("library.uploadDefault")}
        </p>
      )}
      <MediaBrowser
        key={start.at}
        start={start.query}
        onQuery={setQuery}
        pasteAnywhere
        onSelect={(asset) => go(href.asset(asset.id))}
      />
      {/* A member who may not change files is told so by the server. */}
      {/* Offered once there is a search to keep. */}
      {(shown || isNarrowed(query)) && (
        <SaveSearch
          query={query}
          shown={shown}
          onSaved={(search) => {
            searches.reload();
            setStart({ ...start, collection: search.id });
          }}
          onDeleted={() => {
            searches.reload();
            show({});
          }}
        />
      )}
    </>
  );
}
