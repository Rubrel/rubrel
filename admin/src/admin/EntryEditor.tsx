import { lazy, Suspense, useEffect, useRef, useState, useSyncExternalStore, type KeyboardEvent } from "react";
import { LazyBlockEditor, type BlockDocument, type PreviewLink } from "../editor";
import { collectionPath, entryPath, request, type Collection, type Entry } from "./api";
import type { Autosave } from "./autosave";
import type { createEntrySession, Draft, EntrySession } from "./entry-session";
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
import { siteTheme, type SiteTheme } from "./site-theme";
import { StatusBadge } from "./StatusBadge";
import { Heading, Labelled, Pending, TextField } from "./ui";

// Spec: F-EDIT-01, F-EDIT-04, F-EDIT-06, ADR-0037, ADR-0046: one entry, edited with the block editor,
// saved as it is typed and previewed in the site's theme.

// Publishing, history and the conflict notice are chunks of their own, fetched when first needed.
const PublishDialog = lazy(() => import("./PublishDialog"));
const ConflictNotice = lazy(() => import("./ConflictNotice"));

type Loaded = {
  collection: Collection;
  entry: Entry;
  shape: EntryShape;
  theme: SiteTheme;
  // How an entry is saved and published, a chunk fetched with the entry.
  open: typeof createEntrySession;
};

async function loadEntry(collection: string, id: string, themeName?: string): Promise<Loaded> {
  const [found, entry, theme, { createEntrySession: open }] = await Promise.all([
    request<Collection>("GET", collectionPath(collection)),
    request<Entry>("GET", entryPath(collection, id)),
    siteTheme(themeName),
    import("./entry-session"),
  ]);
  return { collection: found, entry, theme, open, shape: shapeOf(found.schema as EntrySchema) };
}

// The entry being edited, its autosave, and what makes leaving safe.
function useDraft({ collection, entry, open }: Loaded) {
  const [session] = useState(() => open(collection.handle, entry, collection.read_only_fields));
  const { autosave } = session;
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
  return { session, autosave, change };
}

const useSaveState = (autosave: Autosave<Draft>) =>
  useSyncExternalStore(autosave.subscribe, autosave.state, autosave.state);

// The top bar's end: the save state, the entry's status and the way to publish it.
function EntryActions({ session, onPublish }: { session: EntrySession; onPublish: () => void }) {
  const state = useSaveState(session.autosave);
  const { entry } = useSyncExternalStore(session.subscribe, session.view);
  return (
    <div className="admin-entry-actions">
      <span role="status" className="admin-save" data-state={state.status}>
        {m(`save.${state.status}`)}
      </span>
      {state.status === "failed" && (
        <button type="button" className="admin-button" onClick={() => void session.autosave.flush()}>
          {m("save.retry")}
        </button>
      )}
      <StatusBadge status={entry.status} />
      <button type="button" className="admin-button admin-primary" onClick={onPublish}>
        {m("editor.publish")}
      </button>
    </div>
  );
}

// What stops the draft from being saved: someone else's save, or what the server refused.
function SaveProblem({ session, onReload }: { session: EntrySession; onReload: () => void }) {
  const state = useSaveState(session.autosave);
  const { theirs } = useSyncExternalStore(session.subscribe, session.view);
  if (theirs) {
    return (
      <Suspense>
        <ConflictNotice session={session} theirs={theirs} onReload={onReload} />
      </Suspense>
    );
  }
  if (state.status !== "failed") return null;
  return (
    <div role="alert" className="admin-problem">
      {messagesOf(state.error).map((message) => (
        <p key={message}>{message}</p>
      ))}
    </div>
  );
}

type ControlProps = {
  field: ScalarField;
  initial: unknown;
  disabled: boolean;
  onValue: (value: unknown) => void;
};

function ScalarControl(props: ControlProps) {
  const { field } = props;
  const [value, setValue] = useState(props.initial);
  const set = (raw: string | boolean) => {
    const next = field.kind === "boolean" || field.options ? valueOf(field, raw) : raw;
    setValue(next);
    props.onValue(valueOf(field, raw));
  };
  return (
    <Labelled label={field.label} help={field.help}>
      {(labelled) => {
        const control = { ...labelled, disabled: props.disabled };
        return field.kind === "boolean" ? (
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
        );
      }}
    </Labelled>
  );
}

type FieldsProps = {
  shape: EntryShape;
  initial: Draft;
  readOnly: string[];
  change: ReturnType<typeof useDraft>["change"];
};

// The slug and the fields that are neither the title nor the document.
function Fields({ shape, initial, readOnly, change }: FieldsProps) {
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
          disabled={readOnly.includes(field.key)}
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

type WorkspaceProps = { loaded: Loaded; canManageStyles: boolean; onReload: () => void };

function Workspace({ loaded, canManageStyles, onReload }: WorkspaceProps) {
  const { collection, entry, shape, theme } = loaded;
  const { session, autosave, change } = useDraft(loaded);
  const [publishing, setPublishing] = useState(false);
  const [initial] = useState(() => autosave.value());
  const readOnly = collection.read_only_fields ?? [];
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
          readOnly={readOnly.includes(titleKey)}
          onKeyDown={toContent}
          onChange={(event) => {
            setTitle(event.target.value);
            change({ [titleKey]: event.target.value });
          }}
        />
      )}
      <Fields shape={shape} initial={initial} readOnly={readOnly} change={change} />
      {shape.document && readOnly.includes(shape.document) && (
        <p className="admin-help">{m("editor.readOnly")}</p>
      )}
      <SaveProblem session={session} onReload={onReload} />
    </div>
  );
  const heading = title || entry.slug || m("entries.untitled");
  const actions = <EntryActions session={session} onPublish={() => setPublishing(true)} />;
  const dialog = publishing && (
    <Suspense>
      <PublishDialog
        session={session}
        canPublish={!!collection.can_publish}
        onClose={() => setPublishing(false)}
        onReload={onReload}
      />
    </Suspense>
  );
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
            {actions}
            {header}
            {dialog}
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
        readOnly={readOnly.includes(documentKey)}
        label={m("schema.content")}
        registry={theme.registry}
        loadStyles={theme.loadStyles}
        loadTheme={theme.loadTheme}
        media={theme.media}
        title={heading}
        back={back}
        header={header}
        actions={actions}
        canManageStyles={canManageStyles}
        preview={async () => {
          if (!(await autosave.flush())) throw new Error("the draft is not saved");
          return request<PreviewLink>("POST", `${session.path}/preview`);
        }}
      />
      {dialog}
    </main>
  );
}

type Props = { collection: string; id: string; theme?: string; canManageStyles: boolean };

export default function EntryEditor(props: Props) {
  // A new attempt opens the entry afresh, after a restore or a conflict.
  const [attempt, setAttempt] = useState(0);
  const load = useLoad(`${props.collection}/${props.id}/${attempt}`, () =>
    loadEntry(props.collection, props.id, props.theme),
  );
  if (!load.data) {
    return (
      <main className="admin-plain">
        <a href={href.entries(props.collection)}>{m("common.cancel")}</a>
        <Pending load={load} />
      </main>
    );
  }
  return (
    <Workspace
      loaded={load.data}
      canManageStyles={props.canManageStyles}
      onReload={() => setAttempt((n) => n + 1)}
    />
  );
}
