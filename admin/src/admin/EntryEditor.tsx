import { confirmAction } from "./confirm";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { lazy, Suspense, useEffect, useRef, useState, useSyncExternalStore, type KeyboardEvent } from "react";
import {
  DRAFT_EVENT,
  LazyBlockEditor,
  OPEN_ENTRY_EVENT,
  type BlockDocument,
  type PreviewLink,
} from "../editor";
import { ApiError, collectionPath, entryPath, may, request, type Collection, type Entry } from "./api";
import type { Autosave } from "./autosave";
import type { createEntrySession, Draft, EntrySession } from "./entry-session";
import { useLoad, messagesOf } from "./load";
import { words } from "./editor-messages";
import { m } from "./messages";
import { guardLeave, href } from "./router";
import { emptyDocument, shapeOf, type EntryShape, type Model } from "./model";
import { siteTheme, type SiteTheme } from "./site-theme";
import { StatusBadge } from "./StatusBadge";
import { Heading, Pending, Problems } from "./ui";
import "./entry.css";

// Spec: F-EDIT-01, F-EDIT-04, F-EDIT-06, ADR-0037, ADR-0046: one entry, edited with the block editor,
// saved as it is typed and previewed in the site's theme.

// Publishing, history and the conflict notice are chunks of their own, fetched when first needed.
const PublishDialog = lazy(() => import("./PublishDialog"));
const ConflictNotice = lazy(() => import("./ConflictNotice"));
const EntryTools = lazy(() => import("./entry/EntryTools"));
type Loaded = {
  collection: Collection;
  entry: Entry;
  shape: EntryShape;
  theme: SiteTheme;
  // The entry's details, a chunk fetched with the entry.
  Details: (typeof import("./entry/Details"))["default"];
  // Where the list it came from is: global content has none, only the global screen.
  back: string;
  // How an entry is saved and published, a chunk fetched with the entry.
  open: typeof createEntrySession;
};

async function loadEntry(collection: string, id: string, themeName?: string): Promise<Loaded> {
  const [found, entry, theme, { createEntrySession: open }, { default: Details }] = await Promise.all([
    request<Collection>("GET", collectionPath(collection)),
    request<Entry>("GET", entryPath(collection, id)),
    siteTheme(themeName),
    import("./entry-session"),
    import("./entry/Details"),
  ]);
  const shape = shapeOf(found.model as Model, entry.data);
  shape.related = found.related;
  // Global content has no page: no slug of its own, nothing for search engines.
  if (found.kind) Object.assign(shape, { seo: false, single: true });
  const back = found.kind ? href.globals : href.entries(collection);
  return { collection: found, entry, theme, open, shape, back, Details };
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
    const release = guardLeave(async () => (await autosave.flush()) || confirmAction(m("save.leave")));
    return () => {
      release();
      window.removeEventListener("beforeunload", unload);
      window.removeEventListener("rubrel:signed-in", resume);
      void autosave.flush();
    };
  }, [autosave]);
  const change = (patch: Draft["data"], slug = autosave.value().slug) => {
    autosave.change({ slug, data: { ...autosave.value().data, ...patch } });
    window.dispatchEvent(new Event(DRAFT_EVENT));
  };
  return { session, autosave, change };
}

const useSaveState = (autosave: Autosave<Draft>) =>
  useSyncExternalStore(autosave.subscribe, autosave.state, autosave.state);

const useSession = (session: EntrySession) => ({
  ...useSyncExternalStore(session.subscribe, session.view),
  state: useSaveState(session.autosave),
});

// The top bar's end: the save state, the entry's status and the way to publish it.
function EntryActions({ session, onPublish }: { session: EntrySession; onPublish: () => void }) {
  const { state, entry } = useSession(session);
  return (
    <div className="admin-entry-actions">
      <span role="status" className="admin-save" data-state={state.status}>
        {words(`save.${state.status}`)}
      </span>
      {state.status === "failed" && (
        <Button variant="outline" type="button" onClick={() => void session.autosave.flush()}>
          {words("save.retry")}
        </Button>
      )}
      <span data-help-target="entry.status">
        <StatusBadge status={entry.status} />
      </span>
      <Button
        type="button"

        data-help-target="entry.publish"
        onClick={onPublish}
      >
        {words("editor.publish")}
      </Button>
    </div>
  );
}

// What stops the draft from being saved: someone else's save, or what the server refused.
function SaveProblem({ session, onReload }: { session: EntrySession; onReload: () => void }) {
  const { state, theirs } = useSession(session);
  if (theirs) {
    return (
      <Suspense>
        <ConflictNotice session={session} theirs={theirs} onReload={onReload} />
      </Suspense>
    );
  }
  if (state.status !== "failed") return null;
  return (
    <div role="alert" className="text-sm text-destructive">
      {messagesOf(state.error).map((message) => (
        <p key={message}>{message}</p>
      ))}
    </div>
  );
}

// The fields of the sidebar's tab that the server refused, by key: the title and the document have their
// own place, and what the server said of them shows under the title.
function refused(error: unknown, own: (string | undefined)[]): Record<string, string> {
  if (!(error instanceof ApiError)) return {};
  const found: Record<string, string> = {};
  for (const { pointer, detail } of error.fields) {
    const key = pointer.replace(/^\/(data\/)?/, "").split("/")[0] ?? "";
    if (key && !own.includes(key) && !(key in found)) found[key] = detail;
  }
  return found;
}

// Someone else having the entry open concerns the whole page: it is not kept in the sidebar.
function LockWarning(props: { show: boolean; collection: string; id: string }) {
  if (!props.show) return null;
  return (
    <Suspense>
      <EntryTools collection={props.collection} id={props.id} lock templates={false} />
    </Suspense>
  );
}

// What the server refused, by the draft's save or by a publish: the fields of the sidebar's tab among them.
function useRefusals(autosave: Autosave<Draft>, own: (string | undefined)[]) {
  // What a publish refused, until the next attempt.
  const [publishError, setPublishError] = useState<unknown>(null);
  const saving = useSaveState(autosave);
  const problems = {
    ...refused(publishError, own),
    ...(saving.status === "failed" ? refused(saving.error, own) : {}),
  };
  // True when a field of the sidebar's tab is behind it: the tab opens on the first one.
  const onProblem = (error: unknown) => {
    setPublishError(error);
    if (Object.keys(refused(error, own)).length === 0) return false;
    setTimeout(
      () => window.dispatchEvent(new CustomEvent(OPEN_ENTRY_EVENT, { detail: { invalid: true } })),
      100,
    );
    return true;
  };
  return { publishError, setPublishError, problems, onProblem };
}

// Enter in the title moves on to the content, as in a document.
function toContent(event: KeyboardEvent) {
  if (event.key !== "Enter" || event.nativeEvent.isComposing) return;
  event.preventDefault();
  document.querySelector<HTMLElement>(".rubrel-editor")?.focus();
}

type WorkspaceProps = { loaded: Loaded; canManageStyles: boolean; onReload: () => void };

function Workspace({ loaded, canManageStyles, onReload }: WorkspaceProps) {
  const { collection, entry, shape, theme, Details } = loaded;
  const { session, autosave, change } = useDraft(loaded);
  const [publishing, setPublishing] = useState(false);
  const [initial] = useState(() => autosave.value());
  const readOnly = collection.read_only_fields ?? [];
  const locked = (key: string | undefined) => !!key && readOnly.includes(key);
  const titleKey = shape.title?.key;
  const [title, setTitle] = useState(() => String((titleKey && initial.data[titleKey]) ?? ""));
  const [unsupported, setUnsupported] = useState(false);
  const { publishError, setPublishError, problems, onProblem } = useRefusals(autosave, [
    titleKey,
    shape.document,
  ]);
  // The editor reports its own tidying (block ids) as a change: opening an entry writes nothing.
  const touched = useRef(false);
  const touch = () => {
    touched.current = true;
  };
  const back = {
    href: loaded.back,
    label: words("editor.back", { collection: collection.name }),
  };
  const details = (panel: boolean) => (
    <Details
      shape={shape}
      entry={{ collection: collection.handle, id: entry.id }}
      read={() => autosave.value()}
      problems={problems}
      readOnly={readOnly}
      change={change}
      panel={panel}
      translations={{
        canCreate: !!collection.can_create,
        // The copy is made of the saved draft: what is typed is saved first.
        leave: () => session.autosave.flush(),
        onReload,
      }}
    />
  );
  const inline = !shape.document;
  const header = (
    <div className="admin-entry-head">
      {titleKey && (
        <Input
          className="admin-title-input"
          data-help-target="entry.title"
          aria-label={shape.title?.label}
          placeholder={shape.title?.label}
          value={title}
          readOnly={locked(titleKey)}
          onKeyDown={toContent}
          onChange={(event) => {
            setTitle(event.target.value);
            change({ [titleKey]: event.target.value });
          }}
        />
      )}
      {inline && details(false)}
      {locked(shape.document) && <p className="text-xs text-muted-foreground">{words("editor.readOnly")}</p>}
      <LockWarning show={!inline} collection={collection.handle} id={entry.id} />
      <SaveProblem session={session} onReload={onReload} />
      <Problems error={publishError} />
    </div>
  );
  const heading = title || entry.slug || m("entries.untitled");
  const actions = (
    <EntryActions
      session={session}
      onPublish={() => {
        setPublishError(null);
        setPublishing(true);
      }}
    />
  );
  const dialog = publishing && (
    <Suspense>
      <PublishDialog
        session={session}
        canPublish={!!collection.can_publish}
        onClose={() => setPublishing(false)}
        onReload={onReload}
        onProblem={(error) => {
          if (onProblem(error)) setPublishing(false);
        }}
      />
    </Suspense>
  );
  if (unsupported || !shape.document) {
    return (
      <main className="admin-plain">
        <a href={back.href}>{back.label}</a>
        <Heading>{heading}</Heading>
        {unsupported ? (
          <p role="alert" className="text-sm text-destructive">
            {words("editor.unsupported")}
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
      <h1 className="sr-only" tabIndex={-1} data-screen-title>
        {heading}
      </h1>
      <LazyBlockEditor
        value={(initial.data[documentKey] as BlockDocument | undefined) ?? emptyDocument()}
        onChange={(value) => {
          if (touched.current) change({ [documentKey]: value });
        }}
        onContentError={() => setUnsupported(true)}
        readOnly={locked(documentKey)}
        label={m("schema.content")}
        registry={theme.registry}
        loadStyles={theme.loadStyles}
        loadTheme={theme.loadTheme}
        media={theme.media}
        title={heading}
        back={back}
        header={header}
        entry={{ panel: details(true), issues: Object.keys(problems).length }}
        actions={actions}
        canManageStyles={canManageStyles}
        canLock={may.templates}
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
