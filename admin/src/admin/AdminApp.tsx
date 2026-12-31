import { Button } from "@/components/ui/button";
import { lazy, Suspense, useEffect, useEffectEvent, useRef, useState, type ReactNode } from "react";
import { ApiError, may, onSessionEnd, request, setCsrf, type Session } from "./api";
import { m } from "./messages";
import { go, href, mayLeave, useRoute, type Route } from "./router";
import Shell from "./Shell";
import { Heading, Loading } from "./ui";
import "./admin.css";

// Spec: F-CONT-01, F-EDIT-01, ADR-0046: the admin served at /admin/. The entry editor, with the block
// editor, is a chunk of its own.
// Before the admin: signing in, adding a second factor, signing in again.
const SignInScreen = lazy(() => import("./SignInScreen"));
const EnrolScreen = lazy(() => import("./factor/EnrolScreen"));
const ExpiredDialog = lazy(() => import("./ExpiredDialog"));
const Collections = lazy(() => import("./lists/Collections"));
const Entries = lazy(() => import("./lists/Entries"));
const Home = lazy(() => import("./lists/Home"));
const EntryEditor = lazy(() => import("./EntryEditor"));
const FieldEditor = lazy(() => import("./modelling/FieldEditor"));
const FieldSets = lazy(() => import("./modelling/FieldSets"));
const MediaScreen = lazy(() => import("./media/MediaScreen"));
const LanguageChoice = lazy(() => import("./access/LanguageChoice"));
const Access = lazy(() => import("./access/Access"));
// One screen for each part of the site's settings, each its own chunk.
const SETTINGS = {
  general: lazy(() => import("./site-settings/GeneralScreen")),
  redirects: lazy(() => import("./site-settings/RedirectsScreen")),
  ai: lazy(() => import("./site-settings/AiScreen")),
  providers: lazy(() => import("./ai/ProvidersScreen")),
  traffic: lazy(() => import("./agents/AgentTraffic")),
};
// A form of its own at the end of the general settings: the sites whose videos pages may play (ADR 0102).
const EmbedProviders = lazy(() => import("./site-settings/EmbedProviders"));
const NewCollection = lazy(() => import("./NewCollection"));
// The command palette and the help, with their keys (F-RECH-01, F-AIDE-01).
const Tools = lazy(() => import("./shell/Tools"));
const Extensions = lazy(() => import("./extensions/ExtensionsScreen"));
const SiteScreen = lazy(() => import("./site/SiteScreen"));

// undefined while asking the server, null when signed out.
function useSession() {
  const [session, setSession] = useState<Session | null | undefined>(undefined);
  const [expired, setExpired] = useState(false);
  const [unreachable, setUnreachable] = useState(false);
  const signedIn = (next: Session) => {
    setCsrf(next.csrf_token);
    may.templates = next.permissions.manage_templates;
    may.settings = next.permissions.manage_settings;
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
  // Without the token at hand: give the unsaved work up and go back to the sign-in screen.
  const discard = () => {
    setCsrf("");
    setSession(null);
    go(href.collections);
  };
  const signOut = async () => {
    if (!(await mayLeave())) return;
    await request("DELETE", "/session").catch(() => undefined);
    discard();
  };
  const retry = () => {
    setUnreachable(false);
    check();
  };
  return { session, expired, unreachable, retry, signedIn, signOut, discard };
}

// One navigation: content first, then the site and its people, then oneself. A section the session
// cannot open is not offered; the server checks every request whatever it says.
const sections = (may: Session["permissions"]) =>
  (
    [
      [href.collections, "nav.collections", true, "nav.content"],
      // Site administrators keep them (ADR 0055); whoever else may read them still can, by address.
      [href.menus, "nav.menus", may.manage_settings, "nav.content"],
      [href.globals, "nav.globals", may.manage_settings, "nav.content"],
      [href.media, "nav.media", may.read_media, "nav.content"],
      [href.settings("general"), "nav.general", may.manage_settings, "nav.site"],
      [href.settings("redirects"), "nav.redirects", may.manage_settings, "nav.site"],
      [href.settings("ai"), "nav.ai", may.manage_settings, "nav.site"],
      [href.settings("providers"), "nav.providers", may.manage_settings, "nav.site"],
      [href.settings("traffic"), "nav.traffic", may.manage_settings, "nav.site"],
      [href.access("help"), "nav.help", may.manage_help, "nav.site"],
      [href.extensions, "nav.extensions", may.manage_extensions, "nav.site"],
      [href.access("users"), "nav.users", may.read_users, "nav.access"],
      [href.access("audit"), "nav.audit", may.read_audit, "nav.access"],
      [href.access("webhooks"), "nav.webhooks", may.manage_webhooks, "nav.access"],
      [href.access("import"), "nav.import", may.manage_imports, "nav.site"],
      [href.access("profile"), "nav.profile", true, "nav.account"],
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

// The screens a permission opens; without it, the address leads nowhere and the list of collections shows.
function guarded(route: Route, may: Session["permissions"]) {
  const manage = may.manage_schema;
  if (route.screen === "newCollection" && manage) return titled(m("collections.new"), <NewCollection />);
  if (route.screen === "settings" && may.manage_settings) {
    const Page = SETTINGS[route.page];
    return titled(
      m(`nav.${route.page}`),
      <>
        <Page />
        {route.page === "general" && <EmbedProviders />}
      </>,
    );
  }
  if (route.screen === "extensions" && may.manage_extensions)
    return titled(m("nav.extensions"), <Extensions />);
  if (route.screen === "media" && may.read_media) {
    return later(<MediaScreen id={route.id} canDelete={may.delete_media} />);
  }
  if (route.screen === "fieldSets" && manage) return later(<FieldSets />);
  if (route.screen === "fields" && manage) {
    return later(<FieldEditor key={route.collection} collection={route.collection} />);
  }
}

function Screen({ route, session }: { route: Route; session: Session }) {
  const manage = session.permissions.manage_schema;
  switch (route.screen) {
    case "site": {
      const screen = <SiteScreen kind={route.kind} handle={route.handle} canModel={manage} />;
      return route.handle ? later(screen) : titled(m(`nav.${route.kind}s`), screen);
    }
    case "entries":
      return later(<Entries collection={route.collection} canModel={manage} />);
    case "home":
      return later(<Home session={session} />);
    case "access":
      return (
        <>
          {later(<Access page={route.page} id={route.id} session={session} />)}
          {route.page === "profile" && (
            <Suspense>
              <LanguageChoice />
            </Suspense>
          )}
        </>
      );
  }
  return guarded(route, session.permissions) ?? later(<Collections canCreate={manage} />);
}

// Moves the focus to the new screen's title; the first screen keeps the browser's own start.
function useScreenFocus(route: Route) {
  const key = JSON.stringify(route);
  const first = useRef(key);
  useEffect(() => {
    if (first.current === key) return;
    first.current = "";
    // A lazy screen draws its title once its code is here.
    const focus = () => {
      const title = document.querySelector<HTMLElement>("[data-screen-title]");
      title?.focus();
      return !!title;
    };
    if (focus()) return;
    const watch = new MutationObserver(() => focus() && watch.disconnect());
    watch.observe(document.body, { childList: true, subtree: true });
    return () => watch.disconnect();
  }, [key]);
}

export default function AdminApp() {
  const { session, expired, unreachable, retry, signedIn, signOut, discard } = useSession();
  const route = useRoute();
  useScreenFocus(route);
  if (session === undefined) {
    return (
      <main className="admin-sign-in">
        <h1 className="font-display text-title-2 font-medium wrap-anywhere">Rubrel</h1>
        {unreachable ? (
          <>
            <p role="alert">{m("session.unreachable")}</p>
            <Button variant="outline" type="button" onClick={retry}>
              {m("common.retry")}
            </Button>
          </>
        ) : (
          <Loading />
        )}
      </main>
    );
  }
  if (session === null) return later(<SignInScreen onSignedIn={signedIn} />);
  if (session.second_factor_due) return later(<EnrolScreen onDone={retry} onSignOut={signOut} />);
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
        <Shell session={session} sections={sections(session.permissions)} onSignOut={signOut} tools={tools}>
          <Screen route={route} session={session} />
        </Shell>
      )}
      {expired && (
        <Suspense>
          <ExpiredDialog onSignedIn={signedIn} onDiscard={discard} />
        </Suspense>
      )}
    </>
  );
}
