import { Button } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { lazy, useReducer, useState, type FormEvent } from "react";
import AssistPanel from "../ai/AssistPanel";
import { FieldList } from "../entry/FieldList";
import "../entry/fields.css";
import { useLoad } from "../load";
import { href } from "../router";
import { Labelled, Problems } from "../ui";
import { getAsset, type Asset } from "./api";
import { fileAsset, listLibraries, similarAssets, type Library } from "./libraries-api";
import { lm } from "./library-messages";
import { Thumbnail } from "./Thumbnail";

const AssetDetail = lazy(() => import("./AssetDetail"));

// Spec: F-MED-02, F-MED-05, ADR-0090: what a file's page adds to its details: its library, the
// metadata that library asks for, and the images that look like it.

function Filing({ asset, libraries }: { asset: Asset; libraries: Library[] }) {
  const [library, setLibrary] = useState(asset.library ?? "default");
  const [stored, setStored] = useState(asset.library ?? "default");
  const [data, setData] = useState<Record<string, unknown>>(asset.data ?? {});
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const fields = libraries.find((l) => l.handle === stored)?.fields ?? [];
  const run = (change: Parameters<typeof fileAsset>[1]) => {
    setError(null);
    setSaved(false);
    fileAsset(asset.id, change).then((next) => {
      setStored(next.library ?? "default");
      setSaved(true);
    }, setError);
  };
  const save = (event: FormEvent) => {
    event.preventDefault();
    // Only the fields of the library: the values of another one it came from are left behind.
    run({ data: Object.fromEntries(fields.map((f) => [f.key ?? "", data[f.key ?? ""]])) });
  };
  if (libraries.length < 2 && fields.length === 0) return null;
  return (
    <section aria-labelledby="media-filing" className="flex w-full max-w-md flex-col items-start gap-4">
      <h2 id="media-filing">{lm("filing.title")}</h2>
      {libraries.length > 1 && (
        <div className="flex flex-wrap items-end gap-2">
          <Labelled label={lm("library.label")}>
            {(control) => (
              <NativeSelect {...control} value={library} onChange={(e) => setLibrary(e.target.value)}>
                {libraries.map((l) => (
                  <NativeSelectOption key={l.handle} value={l.handle}>
                    {l.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </Labelled>
          <Button variant="outline" type="button" onClick={() => run({ library })}>
            {lm("filing.move")}
          </Button>
        </div>
      )}
      {fields.length > 0 && (
        <form onSubmit={save} className="flex w-full flex-col items-start gap-4" key={stored}>
          <FieldList fields={fields} data={data} onData={setData} />
          <Button type="submit">{lm("filing.save")}</Button>
        </form>
      )}
      <p role="status" className="text-xs text-muted-foreground">
        {saved && lm("filing.saved")}
      </p>
      <Problems error={error} />
    </section>
  );
}

function Similar({ id }: { id: string }) {
  const { data } = useLoad(id, () => similarAssets(id));
  if (!data) return null;
  return (
    <section aria-labelledby="media-similar" className="flex w-full max-w-md flex-col items-start gap-2">
      <h2 id="media-similar">{lm("similar.title")}</h2>
      <p className="text-xs text-muted-foreground">{lm("similar.help")}</p>
      {data.assets.length === 0 ? (
        <p>{lm("similar.none")}</p>
      ) : (
        <ul className="media-grid w-full">
          {data.assets.map((asset) => (
            <li key={asset.id}>
              <a href={href.asset(asset.id)}>
                <Thumbnail asset={asset} />
                <span className="media-name">{asset.filename}</span>
              </a>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export default function AssetPage({ id, canDelete }: { id: string; canDelete: boolean }) {
  const load = useLoad(id, () => Promise.all([getAsset(id), listLibraries()]));
  const [asset, libraries] = load.data ?? [];
  const [round, again] = useReducer((n: number) => n + 1, 0);
  return (
    <>
      <AssetDetail key={round} id={id} canDelete={canDelete} />
      <AssistPanel target={`assets/${id}`} onReload={again} />
      {asset && libraries && (
        <>
          <Filing asset={asset} libraries={libraries.libraries} />
          {asset.preview_url && <Similar id={id} />}
        </>
      )}
    </>
  );
}
