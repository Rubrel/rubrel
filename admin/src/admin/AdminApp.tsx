import { lazy, Suspense, useEffect, useEffectEvent, useRef, useState, type ReactNode } from "react";
import { ApiError, onSessionEnd, request, setCsrf, type Session } from "./api";
import { Collections } from "./Collections";
import { Entries } from "./Entries";
import { m } from "./messages";
import { go, href, mayLeave, useRoute, type Route } from "./router";
import { SignInForm } from "./SignIn";
import { Heading } from "./ui";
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

function Shell(props: { session: Session; onSignOut: () => void; children: ReactNode }) {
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
        <nav aria-label={m("nav.label")}>
          <a href={href.collections} className="admin-nav-link">
            {m("nav.collections")}
          </a>
          <a href={href.media} className="admin-nav-link">
            {m("nav.media")}
          </a>
          {props.session.permissions.read_users && (
            <a href={href.access("users")} className="admin-nav-link">
              {m("nav.users")}
            </a>
          )}
          {props.session.permissions.read_audit && (
            <a href={href.access("audit")} className="admin-nav-link">
              {m("nav.audit")}
            </a>
          )}
          <a href={href.access("profile")} className="admin-nav-link">
            {m("nav.profile")}
          </a>
          {props.session.permissions.manage_settings && (
            <a href={href.seo} className="admin-nav-link">
              {m("nav.seo")}
            </a>
          )}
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
  const manage = session.permissions.manage_schema;
  if (route.screen === "newCollection" && manage) {
    return (
      <>
        <Heading>{m("collections.new")}</Heading>
        <Suspense fallback={<p role="status">{m("session.loading")}</p>}>
          <NewCollection />
        </Suspense>
      </>
    );
  }
  if (route.screen === "entries") return <Entries collection={route.collection} canModel={manage} />;
  if (route.screen === "seo" && session.permissions.manage_settings) {
    // The title is here, not in the lazy screen, so that the focus finds it at once.
    return (
      <>
        <Heading>{m("nav.seo")}</Heading>
        <Suspense>
          <SeoScreen />
        </Suspense>
      </>
    );
  }
  if (route.screen === "access") {
    return (
      <Suspense fallback={<p role="status">{m("session.loading")}</p>}>
        <Access page={route.page} id={route.id} session={session} />
      </Suspense>
    );
  }
  if (route.screen === "media") {
    return (
      <Suspense fallback={<p role="status">{m("session.loading")}</p>}>
        <MediaScreen id={route.id} />
      </Suspense>
    );
  }
  if (route.screen === "fieldSets" && manage) {
    return (
      <Suspense fallback={<p role="status">{m("session.loading")}</p>}>
        <FieldSets />
      </Suspense>
    );
  }
  if (route.screen === "fields" && manage) {
    return (
      <Suspense fallback={<p role="status">{m("session.loading")}</p>}>
        <FieldEditor key={route.collection} collection={route.collection} />
      </Suspense>
    );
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
          <p role="status">{m("session.loading")}</p>
        )}
      </main>
    );
  }
  if (session === null) return <SignInScreen onSignedIn={signedIn} />;
  return (
    <>
      {route.screen === "entry" ? (
        <Suspense fallback={<p role="status">{m("session.loading")}</p>}>
          <EntryEditor
            key={route.id}
            collection={route.collection}
            id={route.id}
            theme={session.theme}
            canManageStyles={session.permissions.manage_styles}
          />
        </Suspense>
      ) : (
        <Shell session={session} onSignOut={signOut}>
          <Screen route={route} session={session} />
        </Shell>
      )}
      {expired && <ExpiredDialog onSignedIn={signedIn} onDiscard={discard} />}
    </>
  );
}
