import { Textarea } from "@/components/ui/textarea";
import { Button } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { useState, type FormEvent, type MouseEvent } from "react";
import { useLoad } from "../load";
import { go, href } from "../router";
import { Heading, Labelled, Pending, Problems, TextField } from "../ui";
import { deleteAsset, usagesOf, getAsset, type Asset, type Ratio, type Rect, type Usage } from "./api";
import { describeAsset, removeCrop, setCrop, setFocalPoint } from "./asset-api";
import { automaticCrop, fitCrop, RATIOS } from "./geometry";
import { mm } from "./media-messages";
import { isDuplicate, rightsLabel } from "./rights";
import { Thumbnail } from "./Thumbnail";

type Saved = (asset: Asset) => void;

// Runs a change of the file and shows what the server refused.
function useChange(onSaved: Saved) {
  const [error, setError] = useState<unknown>(null);
  const [saved, setSaved] = useState(false);
  const run = (change: Promise<Asset>) => {
    setError(null);
    setSaved(false);
    change.then((asset) => {
      setSaved(true);
      onSaved(asset);
    }, setError);
  };
  const outcome = (
    <>
      <p role="status" className="text-xs text-muted-foreground">
        {saved && mm("media.saved")}
      </p>
      <Problems error={error} />
    </>
  );
  return { run, outcome };
}

function Details({ asset, onSaved }: { asset: Asset; onSaved: Saved }) {
  const [alt, setAlt] = useState(asset.alt ?? "");
  const [credit, setCredit] = useState(asset.credit ?? "");
  const [license, setLicense] = useState(asset.license ?? "");
  const [expires, setExpires] = useState(asset.expires_on ?? "");
  const { run, outcome } = useChange(onSaved);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    run(describeAsset(asset.id, { alt, credit, license, expires_on: expires }));
  };
  return (
    <form
      onSubmit={submit}
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
      aria-label={mm("media.details")}
    >
      {isDuplicate(asset) && (
        <p className="text-xs text-muted-foreground" role="status">
          {mm("media.duplicate.of", { count: asset.duplicates?.length ?? 0 })}
        </p>
      )}
      {asset.thumbnail_url && (
        <Labelled label={mm("media.alt")} help={mm("media.alt.help")}>
          {(control) => (
            <Textarea
              {...control}

              rows={3}
              maxLength={1000}
              value={alt}
              onChange={(e) => setAlt(e.target.value)}
            />
          )}
        </Labelled>
      )}
      <TextField label={mm("media.credit")} maxLength={300} value={credit} onValue={setCredit} />
      <TextField label={mm("media.license")} maxLength={300} value={license} onValue={setLicense} />
      <TextField label={mm("media.expires")} type="date" value={expires} onValue={setExpires} />
      <Button type="submit">{mm("media.save")}</Button>
      {outcome}
    </form>
  );
}

const percent = (value: number) => Math.round(value * 100);

function Slider(props: { label: string; value: number; onValue: (value: number) => void }) {
  return (
    <Labelled label={props.label}>
      {(control) => (
        <input
          {...control}
          type="range"
          min={0}
          max={100}
          value={percent(props.value)}
          aria-valuetext={`${percent(props.value)}%`}
          onChange={(e) => props.onValue(Number(e.target.value) / 100)}
        />
      )}
    </Labelled>
  );
}

function FocalPoint({ asset, onSaved }: { asset: Asset; onSaved: Saved }) {
  const [point, setPoint] = useState(asset.focal_point ?? { x: 0.5, y: 0.5 });
  const { run, outcome } = useChange(onSaved);
  const pick = (event: MouseEvent<HTMLElement>) => {
    const box = event.currentTarget.getBoundingClientRect();
    const within = (value: number) => Math.min(1, Math.max(0, value));
    setPoint({
      x: within((event.clientX - box.left) / box.width),
      y: within((event.clientY - box.top) / box.height),
    });
  };
  return (
    <section
      aria-labelledby="media-focal"
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
    >
      <h2 id="media-focal">{mm("media.focal")}</h2>
      <p className="text-xs text-muted-foreground">{mm("media.focal.help")}</p>
      {/* The sliders below do the same from the keyboard. */}
      <div className="media-stage" onClick={pick}>
        <img src={asset.preview_url} alt={asset.alt ?? ""} />
        <span
          className="media-marker"
          aria-hidden="true"
          style={{ insetInlineStart: `${percent(point.x)}%`, insetBlockStart: `${percent(point.y)}%` }}
        />
      </div>
      <Slider label={mm("media.focal.x")} value={point.x} onValue={(x) => setPoint({ ...point, x })} />
      <Slider label={mm("media.focal.y")} value={point.y} onValue={(y) => setPoint({ ...point, y })} />
      <Button variant="outline" type="button" onClick={() => run(setFocalPoint(asset.id, point))}>
        {mm("media.focal.save")}
      </Button>
      {outcome}
    </section>
  );
}

function CropFields({ asset, ratio, onSaved }: { asset: Asset; ratio: Ratio; onSaved: Saved }) {
  const size = { width: asset.width ?? 1, height: asset.height ?? 1 };
  const [rect, setRect] = useState<Rect>(
    () => asset.crops?.[ratio] ?? automaticCrop(size, ratio, asset.focal_point ?? { x: 0.5, y: 0.5 }),
  );
  const { run, outcome } = useChange(onSaved);
  const field = (label: string, key: "x" | "y" | "width") => (
    <TextField
      label={label}
      type="number"
      min={key === "width" ? 1 : 0}
      value={rect[key]}
      onValue={(value) => setRect(fitCrop(size, ratio, { ...rect, [key]: Number(value) || 0 }))}
    />
  );
  const share = (value: number, of: number) => `${(value / of) * 100}%`;
  return (
    <>
      <div className="media-stage">
        <img src={asset.preview_url} alt="" />
        <span
          className="media-crop"
          aria-hidden="true"
          style={{
            insetInlineStart: share(rect.x, size.width),
            insetBlockStart: share(rect.y, size.height),
            inlineSize: share(rect.width, size.width),
            blockSize: share(rect.height, size.height),
          }}
        />
      </div>
      <div className="media-numbers">
        {field(mm("media.crop.left"), "x")}
        {field(mm("media.crop.top"), "y")}
        {field(mm("media.crop.width"), "width")}
      </div>
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" type="button" onClick={() => run(setCrop(asset.id, ratio, rect))}>
          {mm("media.crop.save")}
        </Button>
        {asset.crops?.[ratio] && (
          <Button variant="outline" type="button" onClick={() => run(removeCrop(asset.id, ratio))}>
            {mm("media.crop.remove")}
          </Button>
        )}
      </div>
      {outcome}
    </>
  );
}

function Crops({ asset, onSaved }: { asset: Asset; onSaved: Saved }) {
  const [ratio, setRatio] = useState<Ratio>("square");
  return (
    <section
      aria-labelledby="media-crops"
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
    >
      <h2 id="media-crops">{mm("media.crops")}</h2>
      <p className="text-xs text-muted-foreground">{mm("media.crops.help")}</p>
      <Labelled label={mm("media.crop.format")}>
        {(control) => (
          <NativeSelect
            {...control}
            className="w-full"
            value={ratio}
            onChange={(e) => setRatio(e.target.value as Ratio)}
          >
            {RATIOS.map((name) => (
              <NativeSelectOption key={name} value={name}>
                {mm(`media.ratio.${name}`)}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Labelled>
      <CropFields
        key={`${ratio}${JSON.stringify(asset.crops?.[ratio])}`}
        asset={asset}
        ratio={ratio}
        onSaved={onSaved}
      />
    </section>
  );
}

type Used = { usages: Usage[]; hidden: number };

function UsageList({ used }: { used: Used }) {
  if (used.usages.length === 0 && used.hidden === 0) return <p>{mm("media.usage.none")}</p>;
  return (
    <>
      <ul>
        {used.usages.map((u) => (
          <li key={`${u.collection}/${u.entry_id}`}>
            <a href={href.entry(u.collection, u.entry_id)}>{u.title || u.slug}</a> ({u.collection}
            {u.published && `, ${mm("media.usage.online")}`})
          </li>
        ))}
      </ul>
      {used.hidden > 0 && <p>{mm("media.usage.hidden", { count: used.hidden })}</p>}
    </>
  );
}

// Where the file is used, and its deletion: a used file asks twice.
function Usages({ asset, canDelete }: { asset: Asset; canDelete: boolean }) {
  const load = useLoad(asset.id, () => usagesOf(asset.id));
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const used = load.data;
  const isUsed = !!used && used.usages.length + used.hidden > 0;
  const remove = () => {
    setError(null);
    deleteAsset(asset.id, isUsed).then(
      () => go(href.media),
      (failure) => {
        setError(failure);
        // It may have been placed in an entry since the list was read.
        load.reload();
      },
    );
  };
  return (
    <section
      aria-labelledby="media-usage"
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
    >
      <h2 id="media-usage">{mm("media.usage")}</h2>
      {used ? <UsageList used={used} /> : <Pending load={load} />}
      {canDelete && used && !confirming && (
        <Button variant="outline" type="button" onClick={() => setConfirming(true)}>
          {mm("media.delete")}
        </Button>
      )}
      {used && confirming && (
        <div role="group" aria-label={mm("media.delete")}>
          <p role="alert">
            {mm("media.delete.confirm", { name: asset.filename })} {isUsed && mm("media.delete.used")}
          </p>
          <div className="flex flex-wrap gap-2">
            <Button variant="outline" type="button" onClick={remove}>
              {mm(isUsed ? "media.delete.anyway" : "media.delete")}
            </Button>
            <Button variant="outline" type="button" autoFocus onClick={() => setConfirming(false)}>
              {mm("media.cancel")}
            </Button>
          </div>
        </div>
      )}
      <Problems error={error} />
    </section>
  );
}

export default function AssetDetail({ id, canDelete }: { id: string; canDelete: boolean }) {
  const load = useLoad(id, () => getAsset(id));
  const asset = load.data;
  if (!asset) return <Pending load={load} />;
  return (
    <div className="media-detail">
      <Heading>{asset.filename}</Heading>
      <p className="text-xs text-muted-foreground">
        {asset.mime_type}
        {asset.width ? `, ${asset.width} × ${asset.height}` : ""}
        {asset.rights && ` — ${rightsLabel(asset)}`}
      </p>
      {asset.url && (
        <p>
          <Thumbnail asset={asset} />
          <a href={asset.url}>{mm("media.download")}</a>
        </p>
      )}
      <Details asset={asset} onSaved={load.set} />
      {asset.preview_url && (
        <>
          <FocalPoint key={`focal-${asset.id}`} asset={asset} onSaved={load.set} />
          <Crops asset={asset} onSaved={load.set} />
        </>
      )}
      <Usages asset={asset} canDelete={canDelete} />
    </div>
  );
}
