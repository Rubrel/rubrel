import { lazy, Suspense, useEffect, useEffectEvent, useRef, useState, type ReactNode } from "react";
import { ApiError, onSessionEnd, request, setCsrf, type Session } from "./api";
import { Collections } from "./Collections";
import { Entries } from "./Entries";
import { m } from "./messages";
import { go, href, mayLeave, useRoute, type Route } from "./router";
import { SignInForm } from "./SignIn";
import { Heading, Loading } from "./ui";
import "./admin.css";

// Spec: F-CONT-01, F-EDIT-01, ADR-0046: the admin served at /admin/. The entry editor, with the block
// editor, is a chunk of its own.
const EntryEditor = lazy(() => import("./EntryEditor"));
const FieldEditor = lazy(() => import("./modelling/FieldEditor"));
const FieldSets = lazy(() => import("./modelling/FieldSets"));
const MediaScreen = lazy(() => import("./media/MediaScreen"));
const Access = lazy(() => import("./access/Access"));
const SeoScreen = lazy(() => import("./SeoScreen"));
const NewCollection = lazy(() => import("./NewCollection"));
// The command palette and the help, with their keys (F-RECH-01, F-AIDE-01).
const Tools = lazy(() => import("./shell/Tools"));
const SiteScreen = lazy(() => import("./site/SiteScreen"));

// undefined while asking the server, null when signed out.
function useSession() {
  const [session, setSession] = useState<Session | null | undefined>(undefined);
  const [expired, setExpired] = useState(false);
  const [unreachable, setUnreachable] = useState(false);
  const signedIn = (next: Session) => {
    setCsrf(next.csrf_token);
    setSession(next);
    setExpired(false);
    window.dispatchEvent(new Event("rubrel:signed-in"));
  };
  const check = () => {
    request<Session>("GET", "/session").then(signedIn, (error) => {
      if (error instanceof ApiError && error.status === 401) setSession(null);
      else setUnreachable(true);
    });
  };
  const open = useEffectEvent(check);
  useEffect(() => {
    // A session that ends while working keeps the screen, and what is typed in it, under a dialog.
    onSessionEnd(() => setExpired(true));
    open();
  }, []);
  const signOut = async () => {
    if (!(await mayLeave())) return;
    await request("DELETE", "/session").catch(() => undefined);
    setCsrf("");
    setSession(null);
    go(href.collections);
  };
  const retry = () => {
    setUnreachable(false);
    check();
  };
  // Without the token at hand: give the unsaved work up and go back to the sign-in screen.
  const discard = () => {
    setCsrf("");
    setSession(null);
    go(href.collections);
  };
  return { session, expired, unreachable, retry, signedIn, signOut, discard };
}

function SignInScreen({ onSignedIn }: { onSignedIn: (session: Session) => void }) {
  return (
    <main className="admin-sign-in">
      <p className="admin-lettrine" aria-hidden="true">
        R
      </p>
      <Heading>{m("signIn.title")}</Heading>
      <SignInForm onSignedIn={onSignedIn} />
    </main>
  );
}

function ExpiredDialog(props: { onSignedIn: (session: Session) => void; onDiscard: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => dialog.current?.showModal(), []);
  return (
    // Escape would only leave a screen that can no longer save.
    <dialog
      ref={dialog}
      className="admin-dialog"
      aria-labelledby="admin-expired"
      onCancel={(e) => e.preventDefault()}
    >
      <p id="admin-expired">{m("session.expired")}</p>
      <SignInForm onSignedIn={props.onSignedIn} />
      <button type="button" className="admin-button" onClick={props.onDiscard}>
        {m("session.discard")}
      </button>
    </dialog>
  );
}

// One navigation: content first, then the site and its people, then oneself. A section the session
// cannot open is not offered; the server checks every request whatever it says.
const sections = (may: Session["permissions"]) =>
  (
    [
      [href.collections, "nav.collections", true],
      // Site administrators keep them (ADR 0055); whoever else may read them still can, by address.
      [href.menus, "nav.menus", may.manage_settings],
      [href.globals, "nav.globals", may.manage_settings],
      [href.media, "nav.media", may.read_media],
      [href.seo, "nav.seo", may.manage_settings],
      [href.access("users"), "nav.users", may.read_users],
      [href.access("audit"), "nav.audit", may.read_audit],
      [href.access("profile"), "nav.profile", true],
    ] as const
  ).filter(([, , shown]) => shown);

// A screen whose code is fetched when it is opened.
const later = (screen: ReactNode) => <Suspense fallback={<Loading />}>{screen}</Suspense>;

// The title is here, not in the lazy screen, so that the focus finds it at once.
const titled = (title: string, screen: ReactNode) => (
  <>
    <Heading>{title}</Heading>
    {later(screen)}
  </>
);

type ShellProps = { session: Session; onSignOut: () => void; tools: ReactNode; children: ReactNode };

function Shell(props: ShellProps) {
  return (
    <div className="admin-shell">
      {/* Not an anchor: the address holds the route. */}
      <button
        type="button"
        className="admin-skip"
        onClick={() => document.getElementById("content")?.focus()}
      >
        {m("nav.skip")}
      </button>
      <header className="admin-sidebar">
        <span className="admin-brand">rubrel</span>
        {props.tools}
        <nav aria-label={m("nav.label")}>
          {sections(props.session.permissions).map(([to, label]) => (
            <a
              key={to}
              href={to}
              className="admin-nav-link"
              // The section the address belongs to: it starts with the section's.
              aria-current={(location.hash || href.collections).startsWith(to) && "page"}
            >
              {m(label)}
            </a>
          ))}
        </nav>
        <div className="admin-user">
          <span>{props.session.user.name}</span>
          <button type="button" className="admin-button" onClick={props.onSignOut}>
            {m("session.signOut")}
          </button>
        </div>
      </header>
      <main id="content" className="admin-main" tabIndex={-1}>
        {props.children}
      </main>
    </div>
  );
}

function Screen({ route, session }: { route: Route; session: Session }) {
  const may = session.permissions;
  const manage = may.manage_schema;
  switch (route.screen) {
    case "newCollection":
      if (manage) return titled(m("collections.new"), <NewCollection />);
      break;
    case "site": {
      const screen = <SiteScreen kind={route.kind} handle={route.handle} canModel={manage} />;
      return route.handle ? later(screen) : titled(m(`nav.${route.kind}s`), screen);
    }
    case "entries":
      return <Entries collection={route.collection} canModel={manage} />;
    case "seo":
      if (may.manage_settings) return titled(m("nav.seo"), <SeoScreen />);
      break;
    case "access":
      return later(<Access page={route.page} id={route.id} session={session} />);
    case "media":
      if (may.read_media) return later(<MediaScreen id={route.id} canDelete={may.delete_media} />);
      break;
    case "fieldSets":
      if (manage) return later(<FieldSets />);
      break;
    case "fields":
      if (manage) return later(<FieldEditor key={route.collection} collection={route.collection} />);
      break;
  }
  return <Collections canCreate={manage} />;
}

// Moves the focus to the new screen's title; the first screen keeps the browser's own start.
function useScreenFocus(route: Route) {
  const key = JSON.stringify(route);
  const first = useRef(key);
  useEffect(() => {
    if (first.current === key) return;
    first.current = "";
    document.querySelector<HTMLElement>("[data-screen-title]")?.focus();
  }, [key]);
}

export default function AdminApp() {
  const { session, expired, unreachable, retry, signedIn, signOut, discard } = useSession();
  const route = useRoute();
  useScreenFocus(route);
  if (session === undefined) {
    return (
      <main className="admin-sign-in">
        <h1 className="admin-title">Rubrel</h1>
        {unreachable ? (
          <>
            <p role="alert">{m("session.unreachable")}</p>
            <button type="button" className="admin-button" onClick={retry}>
              {m("common.retry")}
            </button>
          </>
        ) : (
          <Loading />
        )}
      </main>
    );
  }
  if (session === null) return <SignInScreen onSignedIn={signedIn} />;
  const tools = (
    <Suspense>
      <Tools
        route={route}
        session={session}
        screens={sections(session.permissions)}
        onSignOut={signOut}
        bare={route.screen === "entry"}
      />
    </Suspense>
  );
  return (
    <>
      {route.screen === "entry" && tools}
      {route.screen === "entry" ? (
        <Suspense fallback={<Loading />}>
          <EntryEditor
            key={route.id}
            collection={route.collection}
            id={route.id}
            theme={session.theme}
            canManageStyles={session.permissions.manage_styles}
          />
        </Suspense>
      ) : (
        <Shell session={session} onSignOut={signOut} tools={tools}>
          <Screen route={route} session={session} />
        </Shell>
      )}
      {expired && <ExpiredDialog onSignedIn={signedIn} onDiscard={discard} />}
    </>
  );
}
