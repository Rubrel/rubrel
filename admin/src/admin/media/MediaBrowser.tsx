import { useEffect, useEffectEvent, useRef, useState, type DragEvent } from "react";
import { useLoad } from "../load";
import { Pending, Problems, TextField, Labelled } from "../ui";
import { getAsset, listAssets, type Asset, type AssetQuery } from "./api";
import { mm } from "./messages";
import { isDuplicate, rightsLabel } from "./rights";
import { Thumbnail } from "./Thumbnail";
import { useUploads } from "./uploads";
import "./media.css";

// The files of the library with search, filters and upload: the media screen and the editor's picker.

const SEARCH_DELAY_MS = 300;

type BrowserProps = {
  onSelect: (asset: Asset) => void;
  // Narrows the library to one kind, such as the images an image block takes.
  kind?: "image" | "file";
  // Uploads an image pasted anywhere on the page: for the library's own screen, not for the picker,
  // where a paste belongs to the field it is made in.
  pasteAnywhere?: boolean;
  onUploaded?: (asset: Asset) => void;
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
            <select
              {...control}
              className="admin-input"
              value={query.kind ?? ""}
              onChange={(e) => props.onQuery({ ...query, kind: e.target.value as AssetQuery["kind"] })}
            >
              <option value="">{mm("media.kind.all")}</option>
              <option value="image">{mm("media.kind.image")}</option>
              <option value="file">{mm("media.kind.file")}</option>
            </select>
          )}
        </Labelled>
      )}
      <label className="media-check">
        <input
          type="checkbox"
          checked={!!query.expiring}
          onChange={(e) => props.onQuery({ ...query, expiring: e.target.checked })}
        />
        {mm("media.expiring")}
      </label>
      <label className="media-check">
        <input
          type="checkbox"
          checked={!!query.duplicates}
          onChange={(e) => props.onQuery({ ...query, duplicates: e.target.checked })}
        />
        {mm("media.duplicates")}
      </label>
    </div>
  );
}

function Grid({ assets, onSelect }: { assets: Asset[]; onSelect: (asset: Asset) => void }) {
  return (
    <ul className="media-grid" aria-label={mm("media.list")}>
      {assets.map((asset) => (
        <li key={asset.id}>
          <button type="button" className="media-card" onClick={() => onSelect(asset)}>
            <Thumbnail asset={asset} />
            <span className="media-name">{asset.filename}</span>
            {asset.rights && <span className="media-rights">{rightsLabel(asset)}</span>}
            {isDuplicate(asset) && <span className="media-rights">{mm("media.duplicate")}</span>}
          </button>
        </li>
      ))}
    </ul>
  );
}

export function MediaBrowser({ onSelect, kind, pasteAnywhere, onUploaded }: BrowserProps) {
  const [query, setQuery] = useState<AssetQuery>({ kind: kind ?? "" });
  const [search, setSearch] = useState("");
  const [dragging, setDragging] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const input = useRef<HTMLInputElement>(null);
  const load = useLoad(JSON.stringify(query), () => listAssets(query));
  const listing = load.data;

  useEffect(() => {
    const timer = setTimeout(() => setQuery((q) => ({ ...q, q: search })), SEARCH_DELAY_MS);
    return () => clearTimeout(timer);
  }, [search]);

  const uploads = useUploads(async (id) => {
    const asset = await getAsset(id);
    load.reload();
    return asset;
  }, onUploaded);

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
        <button type="button" className="admin-button admin-primary" onClick={() => input.current?.click()}>
          {mm("media.upload")}
        </button>
        <input
          ref={input}
          type="file"
          multiple
          hidden
          accept={kind === "image" ? "image/jpeg,image/png,image/gif,image/webp" : undefined}
          onChange={(e) => {
            uploads.add([...(e.target.files ?? [])]);
            e.target.value = "";
          }}
        />
        <p className="admin-help">{mm("media.drop")}</p>
      </div>
      {uploads.status}
      <Filters query={query} fixedKind={kind} onQuery={setQuery} search={search} onSearch={setSearch} />
      {!listing ? (
        <Pending load={load} />
      ) : listing.assets.length === 0 ? (
        <p className="admin-empty">{mm("media.empty")}</p>
      ) : (
        <Grid assets={listing.assets} onSelect={onSelect} />
      )}
      <p role="status" className="admin-hidden">
        {listing && mm("media.count", { count: listing.assets.length })}
      </p>
      {listing?.page.next && (
        <button type="button" className="admin-button" onClick={more}>
          {mm("media.more")}
        </button>
      )}
      <Problems error={error} />
    </div>
  );
}
