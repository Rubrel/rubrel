import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useEffect, useEffectEvent, useRef, useState, type DragEvent } from "react";
import { useLoad } from "../load";
import { Pending, Problems, TextField, Labelled, EmptyState } from "../ui";
import { getAsset, isNarrowed, listAssets, type Asset, type AssetQuery } from "./api";
import { mm } from "./media-messages";
import { isDuplicate, rightsLabel } from "./rights";
import { Thumbnail } from "./Thumbnail";
import { useUploads } from "./uploads";
import "./media.css";

// The files of the library with search, filters and upload: the media screen and the editor's picker.

const SEARCH_DELAY_MS = 300;

type BrowserProps = {
  onSelect: (asset: Asset) => void;
  // Narrows the library to one kind, such as the images an image block takes.
  kind?: AssetQuery["kind"];
  // What its file chooser offers then.
  accept?: string;
  // Uploads an image pasted anywhere on the page: for the library's own screen, not for the picker,
  // where a paste belongs to the field it is made in.
  pasteAnywhere?: boolean;
  onUploaded?: (asset: Asset) => void;
  // The filters to start from, and each change of them: a library or a smart collection.
  start?: AssetQuery;
  onQuery?: (query: AssetQuery) => void;
};

function Filters(props: {
  query: AssetQuery;
  fixedKind?: string;
  onQuery: (query: AssetQuery) => void;
  onSearch: (text: string) => void;
  search: string;
}) {
  const { query } = props;
  return (
    <div className="media-filters" role="search">
      <TextField label={mm("media.search")} type="search" value={props.search} onValue={props.onSearch} />
      {!props.fixedKind && (
        <Labelled label={mm("media.kind")}>
          {(control) => (
            <NativeSelect
              {...control}
              className="w-full"
              value={query.kind ?? ""}
              onChange={(e) => props.onQuery({ ...query, kind: e.target.value as AssetQuery["kind"] })}
            >
              <NativeSelectOption value="">{mm("media.kind.all")}</NativeSelectOption>
              <NativeSelectOption value="image">{mm("media.kind.image")}</NativeSelectOption>
              <NativeSelectOption value="file">{mm("media.kind.file")}</NativeSelectOption>
            </NativeSelect>
          )}
        </Labelled>
      )}
      <Label className="min-h-9">
        <Checkbox
          checked={!!query.expiring}
          onCheckedChange={(checked) => props.onQuery({ ...query, expiring: checked })}
        />
        {mm("media.expiring")}
      </Label>
      <Label className="min-h-9">
        <Checkbox
          checked={!!query.duplicates}
          onCheckedChange={(checked) => props.onQuery({ ...query, duplicates: checked })}
        />
        {mm("media.duplicates")}
      </Label>
    </div>
  );
}

function Grid({ assets, onSelect }: { assets: Asset[]; onSelect: (asset: Asset) => void }) {
  return (
    <ul className="media-grid" aria-label={mm("media.list")}>
      {assets.map((asset) => (
        <li key={asset.id}>
          <Button
            variant="outline"
            className="h-auto w-full flex-col items-stretch gap-1 bg-card p-2 text-left whitespace-normal"
            onClick={() => onSelect(asset)}
          >
            <Thumbnail asset={asset} />
            <span className="media-name">{asset.filename}</span>
            {asset.rights && <span className="media-rights">{rightsLabel(asset)}</span>}
            {isDuplicate(asset) && <span className="media-rights">{mm("media.duplicate")}</span>}
          </Button>
        </li>
      ))}
    </ul>
  );
}

export function MediaBrowser({
  onSelect,
  kind,
  accept,
  pasteAnywhere,
  onUploaded,
  start,
  onQuery,
}: BrowserProps) {
  const [query, setQuery] = useState<AssetQuery>({ kind: kind ?? "", ...start });
  const [search, setSearch] = useState(start?.q ?? "");
  const [dragging, setDragging] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const input = useRef<HTMLInputElement>(null);
  const load = useLoad(JSON.stringify(query), () => listAssets(query));
  const listing = load.data;

  useEffect(() => {
    const timer = setTimeout(() => setQuery((q) => ({ ...q, q: search })), SEARCH_DELAY_MS);
    return () => clearTimeout(timer);
  }, [search]);

  useEffect(() => onQuery?.(query), [query, onQuery]);

  const uploads = useUploads(
    async (id) => {
      const asset = await getAsset(id);
      load.reload();
      return asset;
    },
    onUploaded,
    query.library,
  );

  // Wherever the focus is: an image pasted on the screen is uploaded.
  const paste = useEffectEvent((event: ClipboardEvent) =>
    uploads.add([...(event.clipboardData?.files ?? [])]),
  );
  useEffect(() => {
    if (!pasteAnywhere) return;
    const listener = (event: ClipboardEvent) => paste(event);
    document.addEventListener("paste", listener);
    return () => document.removeEventListener("paste", listener);
  }, [pasteAnywhere]);

  const drop = (event: DragEvent) => {
    event.preventDefault();
    setDragging(false);
    uploads.add([...event.dataTransfer.files]);
  };

  const more = () => {
    if (!listing) return;
    setError(null);
    listAssets({ ...query, after: listing.page.next }).then(
      (next) => load.set({ assets: [...listing.assets, ...next.assets], page: next.page }),
      setError,
    );
  };

  return (
    <div
      className="media-browser"
      data-dragging={dragging || undefined}
      onDragOver={(e) => {
        e.preventDefault();
        setDragging(true);
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={drop}
    >
      <div className="media-upload">
        <Button type="button" onClick={() => input.current?.click()}>
          {mm("media.upload")}
        </Button>
        <Input
          ref={input}
          type="file"
          multiple
          hidden
          accept={accept}
          onChange={(e) => {
            uploads.add([...(e.target.files ?? [])]);
            e.target.value = "";
          }}
        />
        <p className="text-xs text-muted-foreground">{mm("media.drop")}</p>
      </div>
      {uploads.status}
      <Filters query={query} fixedKind={kind} onQuery={setQuery} search={search} onSearch={setSearch} />
      {!listing ? (
        <Pending load={load} />
      ) : listing.assets.length === 0 ? (
        <EmptyState>{mm(isNarrowed(query, kind) ? "media.empty" : "media.none")}</EmptyState>
      ) : (
        <Grid assets={listing.assets} onSelect={onSelect} />
      )}
      <p role="status" className="sr-only">
        {listing && mm("media.count", { count: listing.assets.length })}
      </p>
      {listing?.page.next && (
        <Button variant="outline" type="button" onClick={more}>
          {mm("media.more")}
        </Button>
      )}
      <Problems error={error} />
    </div>
  );
}
