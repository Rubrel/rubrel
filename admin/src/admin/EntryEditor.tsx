import { useEffect, useRef, useState, useSyncExternalStore, type KeyboardEvent } from "react";
import { createBlockRegistry, LazyBlockEditor, type BlockDocument, type PreviewLink } from "../editor";
import { collectionPath, entryPath, request, type Collection, type Entry } from "./api";
import { createAutosave, type Autosave } from "./autosave";
import { useLoad, messagesOf } from "./load";
import { m } from "./messages";
import { guardLeave, href } from "./router";
import {
  emptyDocument,
  shapeOf,
  valueOf,
  type EntryShape,
  type EntrySchema,
  type ScalarField,
} from "./schema";
import { StatusBadge } from "./StatusBadge";
import { Heading, Labelled, Pending, TextField } from "./ui";

// Spec: F-EDIT-01, F-EDIT-04, F-EDIT-06, ADR-0037, ADR-0046: one entry, edited with the block editor,
// saved as it is typed and previewed in the site's theme.

// The core blocks. A theme's own blocks come to the admin once themes serve their admin assets; until
// then an entry that holds one is not opened, so that saving cannot drop it.
const registry = createBlockRegistry();

type Draft = { slug: string; data: Record<string, unknown> };
type Loaded = { collection: Collection; entry: Entry; shape: EntryShape };

async function loadEntry(collection: string, id: string): Promise<Loaded> {
  const [found, entry] = await Promise.all([
    request<Collection>("GET", collectionPath(collection)),
    request<Entry>("GET", entryPath(collection, id)),
  ]);
  return { collection: found, entry, shape: shapeOf(found.schema as EntrySchema) };
}

// The draft being edited, its autosave, and what makes leaving safe.
function useDraft(collection: string, entry: Entry) {
  const [autosave] = useState(() =>
    createAutosave<Draft>({ slug: entry.slug ?? "", data: entry.data ?? {} }, (value) =>
      request("PUT", entryPath(collection, entry.id), value),
    ),
  );
  useEffect(() => {
    const unload = (event: BeforeUnloadEvent) => {
      if (autosave.dirty()) event.preventDefault();
    };
    const resume = () => void (autosave.dirty() && autosave.flush());
    window.addEventListener("beforeunload", unload);
    window.addEventListener("rubrel:signed-in", resume);
    const release = guardLeave(async () => (await autosave.flush()) || window.confirm(m("save.leave")));
    return () => {
      release();
      window.removeEventListener("beforeunload", unload);
      window.removeEventListener("rubrel:signed-in", resume);
      void autosave.flush();
    };
  }, [autosave]);
  const change = (patch: Draft["data"], slug = autosave.value().slug) =>
    autosave.change({ slug, data: { ...autosave.value().data, ...patch } });
  return { autosave, change };
}

const useSaveState = (autosave: Autosave<Draft>) =>
  useSyncExternalStore(autosave.subscribe, autosave.state, autosave.state);

// The top bar's end: the save state and the entry's status. The publish actions (F-EDIT-03) go here.
function EntryActions({ autosave, status }: { autosave: Autosave<Draft>; status?: string }) {
  const state = useSaveState(autosave);
  return (
    <div className="admin-entry-actions">
      <span role="status" className="admin-save" data-state={state.status}>
        {m(`save.${state.status}`)}
      </span>
      {state.status === "failed" && (
        <button type="button" className="admin-button" onClick={() => void autosave.flush()}>
          {m("save.retry")}
        </button>
      )}
      <StatusBadge status={status} />
    </div>
  );
}

function SaveProblem({ autosave }: { autosave: Autosave<Draft> }) {
  const state = useSaveState(autosave);
  if (state.status !== "failed") return null;
  return (
    <div role="alert" className="admin-problem">
      {messagesOf(state.error).map((message) => (
        <p key={message}>{message}</p>
      ))}
    </div>
  );
}

function ScalarControl(props: { field: ScalarField; initial: unknown; onValue: (value: unknown) => void }) {
  const { field } = props;
  const [value, setValue] = useState(props.initial);
  const set = (raw: string | boolean) => {
    const next = field.kind === "boolean" || field.options ? valueOf(field, raw) : raw;
    setValue(next);
    props.onValue(valueOf(field, raw));
  };
  return (
    <Labelled label={field.label} help={field.help}>
      {(control) =>
        field.kind === "boolean" ? (
          <input
            {...control}
            type="checkbox"
            checked={value === true}
            onChange={(e) => set(e.target.checked)}
          />
        ) : field.options ? (
          <select
            {...control}
            className="admin-input"
            value={String(value ?? "")}
            onChange={(e) => set(e.target.value)}
          >
            {!field.required && <option value="" />}
            {field.options.map((option) => (
              <option key={String(option)} value={String(option)}>
                {String(option)}
              </option>
            ))}
          </select>
        ) : (
          <input
            {...control}
            className="admin-input"
            type={field.kind === "string" ? "text" : "number"}
            required={field.required}
            value={String(value ?? "")}
            onChange={(e) => set(e.target.value)}
          />
        )
      }
    </Labelled>
  );
}

type FieldsProps = { shape: EntryShape; initial: Draft; change: ReturnType<typeof useDraft>["change"] };

// The slug and the fields that are neither the title nor the document.
function Fields({ shape, initial, change }: FieldsProps) {
  const [slug, setSlug] = useState(initial.slug);
  return (
    <details className="admin-fields" open={!shape.document}>
      <summary>{m("editor.details")}</summary>
      <TextField
        label={m("common.slug")}
        help={m("common.slug.help")}
        value={slug}
        onValue={(value) => {
          setSlug(value);
          change({}, value);
        }}
      />
      {shape.fields.map((field) => (
        <ScalarControl
          key={field.key}
          field={field}
          initial={initial.data[field.key]}
          onValue={(value) => change({ [field.key]: value })}
        />
      ))}
      {shape.others.length > 0 && (
        <p className="admin-help">{m("editor.otherFields", { fields: shape.others.join(", ") })}</p>
      )}
    </details>
  );
}

// Enter in the title moves on to the content, as in a document.
function toContent(event: KeyboardEvent) {
  if (event.key !== "Enter" || event.nativeEvent.isComposing) return;
  event.preventDefault();
  document.querySelector<HTMLElement>(".rubrel-editor")?.focus();
}

function Workspace({ loaded, canManageStyles }: { loaded: Loaded; canManageStyles: boolean }) {
  const { collection, entry, shape } = loaded;
  const { autosave, change } = useDraft(collection.handle, entry);
  const [initial] = useState(() => autosave.value());
  const titleKey = shape.title?.key;
  const [title, setTitle] = useState(() => String((titleKey && initial.data[titleKey]) ?? ""));
  const [unsupported, setUnsupported] = useState(false);
  // The editor reports its own tidying (block ids) as a change: opening an entry writes nothing.
  const touched = useRef(false);
  const touch = () => {
    touched.current = true;
  };
  const back = {
    href: href.entries(collection.handle),
    label: m("editor.back", { collection: collection.name }),
  };
  const header = (
    <div className="admin-entry-head">
      {titleKey && (
        <input
          className="admin-title-input"
          aria-label={shape.title?.label}
          placeholder={shape.title?.label}
          value={title}
          onKeyDown={toContent}
          onChange={(event) => {
            setTitle(event.target.value);
            change({ [titleKey]: event.target.value });
          }}
        />
      )}
      <Fields shape={shape} initial={initial} change={change} />
      <SaveProblem autosave={autosave} />
    </div>
  );
  const heading = title || entry.slug || m("entries.untitled");
  if (unsupported || !shape.document) {
    return (
      <main className="admin-plain">
        <a href={back.href}>{back.label}</a>
        <Heading>{heading}</Heading>
        {unsupported ? (
          <p role="alert" className="admin-problem">
            {m("editor.unsupported")}
          </p>
        ) : (
          <>
            <EntryActions autosave={autosave} status={entry.status} />
            {header}
          </>
        )}
      </main>
    );
  }
  const documentKey = shape.document;
  return (
    <main
      className="admin-editor"
      onKeyDownCapture={touch}
      onPointerDownCapture={touch}
      onDropCapture={touch}
    >
      <h1 className="admin-hidden" tabIndex={-1} data-screen-title>
        {heading}
      </h1>
      <LazyBlockEditor
        value={(initial.data[documentKey] as BlockDocument | undefined) ?? emptyDocument()}
        onChange={(value) => {
          if (touched.current) change({ [documentKey]: value });
        }}
        onContentError={() => setUnsupported(true)}
        label={m("schema.content")}
        registry={registry}
        title={heading}
        back={back}
        header={header}
        actions={<EntryActions autosave={autosave} status={entry.status} />}
        canManageStyles={canManageStyles}
        preview={async () => {
          if (!(await autosave.flush())) throw new Error("the draft is not saved");
          return request<PreviewLink>("POST", `${entryPath(collection.handle, entry.id)}/preview`);
        }}
      />
    </main>
  );
}

export default function EntryEditor(props: { collection: string; id: string; canManageStyles: boolean }) {
  const load = useLoad(`${props.collection}/${props.id}`, () => loadEntry(props.collection, props.id));
  if (!load.data) {
    return (
      <main className="admin-plain">
        <a href={href.entries(props.collection)}>{m("common.cancel")}</a>
        <Pending load={load} />
      </main>
    );
  }
  return <Workspace loaded={load.data} canManageStyles={props.canManageStyles} />;
}
