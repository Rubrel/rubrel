import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import {
  SidebarProvider,
  SidebarTrigger,
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { useSidebar } from "@/components/ui/sidebar-context";
import {
  ActivityIcon,
  ArrowRightLeftIcon,
  AsteriskIcon,
  BlocksIcon,
  BotIcon,
  CircleHelpIcon,
  CircleUserIcon,
  FileTextIcon,
  GlobeIcon,
  HouseIcon,
  ImageIcon,
  LogOutIcon,
  MenuIcon,
  ScrollTextIcon,
  SettingsIcon,
  TagsIcon,
  UploadIcon,
  UsersIcon,
  WebhookIcon,
  type LucideIcon,
} from "lucide-react";
import { Fragment, useEffect, useState, type ReactNode } from "react";
import { request, type Collection, type Session } from "./api";
import { m, type AdminKey } from "./messages";
import { href } from "./router";

const ICONS: Partial<Record<AdminKey, LucideIcon>> = {
  "nav.collections": FileTextIcon,
  "nav.menus": MenuIcon,
  "nav.globals": GlobeIcon,
  "nav.media": ImageIcon,
  "nav.general": SettingsIcon,
  "nav.redirects": ArrowRightLeftIcon,
  "nav.ai": BotIcon,
  "nav.providers": AsteriskIcon,
  "nav.traffic": ActivityIcon,
  "nav.help": CircleHelpIcon,
  "nav.extensions": BlocksIcon,
  "nav.users": UsersIcon,
  "nav.audit": ScrollTextIcon,
  "nav.webhooks": WebhookIcon,
  "nav.import": UploadIcon,
  "nav.profile": CircleUserIcon,
};

type Section = readonly [string, AdminKey, boolean, AdminKey];

type Props = {
  session: Session;
  sections: readonly Section[];
  onSignOut: () => void;
  tools: ReactNode;
  children: ReactNode;
};

// The collections themselves, one click from anywhere. Asked again as screens change, so that one just
// made is there; the links already shown stay while it is.
function useCollectionLinks(): { content: Collection[]; terms: Collection[] } {
  const [found, setFound] = useState<{ content: Collection[]; terms: Collection[] }>({
    content: [],
    terms: [],
  });
  const screen = location.hash;
  useEffect(() => {
    let current = true;
    request<{ collections: Collection[] }>("GET", "/collections").then(
      ({ collections }) => {
        // Classifications are not content: they have a group of their own, and do not push content out.
        const own = collections.filter((c) => !c.kind);
        if (current) {
          setFound({
            content: own.filter((c) => !c.classification).slice(0, 8),
            terms: own.filter((c) => c.classification).slice(0, 8),
          });
        }
      },
      // The "Collections" link still leads to them.
      () => undefined,
    );
    return () => {
      current = false;
    };
  }, [screen]);
  return found;
}

function Item({ to, current, children }: { to: string; current: boolean; children: ReactNode }) {
  const { setOpenMobile } = useSidebar();
  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        render={<a href={to} aria-current={current ? "page" : undefined} />}
        onClick={() => setOpenMobile(false)}
      >
        {children}
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}

function Navigation({ sections }: { sections: readonly Section[] }) {
  const { content: collections, terms } = useCollectionLinks();
  // The section the address belongs to starts it; a collection of its own link takes over from "Collections".
  const at = (to: string) => location.hash === to || location.hash.startsWith(`${to}/`);
  const groups = [...new Set(sections.map(([, , , group]) => group))];
  return (
    <SidebarContent aria-label={m("nav.label")}>
      {groups.map((group) => (
        <Fragment key={group}>
          <SidebarGroup>
            <SidebarGroupLabel>{m(group)}</SidebarGroupLabel>
            <SidebarMenu>
              {group === "nav.content" && (
                <Item to={href.home} current={location.hash === href.home || location.hash === ""}>
                  <HouseIcon aria-hidden="true" />
                  {m("nav.home")}
                </Item>
              )}
              {sections
                .filter(([, , , own]) => own === group)
                .map(([to, label]) => {
                  const Icon = ICONS[label];
                  const list = label === "nav.collections";
                  return (
                    <Fragment key={to}>
                      <Item
                        to={to}
                        current={
                          at(to) &&
                          !(list && [...collections, ...terms].some((c) => at(href.entries(c.handle))))
                        }
                      >
                        {Icon && <Icon aria-hidden="true" />}
                        {m(label)}
                      </Item>
                      {list &&
                        collections.map((c) => (
                          <Item
                            key={c.handle}
                            to={href.entries(c.handle)}
                            current={at(href.entries(c.handle))}
                          >
                            <span className="truncate pl-6">{c.name}</span>
                          </Item>
                        ))}
                    </Fragment>
                  );
                })}
            </SidebarMenu>
          </SidebarGroup>
          {group === "nav.content" && terms.length > 0 && (
            <SidebarGroup>
              <SidebarGroupLabel>{m("nav.classifications")}</SidebarGroupLabel>
              <SidebarMenu>
                {terms.map((c) => (
                  <Item key={c.handle} to={href.entries(c.handle)} current={at(href.entries(c.handle))}>
                    <TagsIcon aria-hidden="true" />
                    <span className="truncate">{c.name}</span>
                  </Item>
                ))}
              </SidebarMenu>
            </SidebarGroup>
          )}
        </Fragment>
      ))}
    </SidebarContent>
  );
}

const Brand = () => (
  <a href={href.home} className="px-2 text-heading font-bold tracking-tight text-foreground no-underline">
    rubrel
  </a>
);

function Account({ session, onSignOut }: { session: Session; onSignOut: () => void }) {
  return (
    <SidebarFooter className="flex flex-row items-center gap-2 border-t border-sidebar-border">
      <Avatar aria-hidden="true">
        <AvatarFallback className="bg-accent font-semibold uppercase">
          {session.user.name.slice(0, 1)}
        </AvatarFallback>
      </Avatar>
      <span className="min-w-0 flex-1 truncate text-sm font-medium">{session.user.name}</span>
      <Button variant="ghost" size="icon" aria-label={m("session.signOut")} onClick={onSignOut}>
        <LogOutIcon />
      </Button>
    </SidebarFooter>
  );
}

// The sidebar of a wide screen; on a narrow one a bar with the two tools, and the sidebar as a sheet.
function Frame(props: Props) {
  const { isMobile, setOpenMobile } = useSidebar();
  useEffect(() => {
    const close = () => setOpenMobile(false);
    window.addEventListener("hashchange", close);
    return () => window.removeEventListener("hashchange", close);
  }, [setOpenMobile]);
  return (
    <>
      {/* Not an anchor: the address holds the route. */}
      <Button
        variant="outline"
        className="absolute -top-40 left-2 z-20 focus:top-2"
        onClick={() => document.getElementById("content")?.focus()}
      >
        {m("nav.skip")}
      </Button>
      {isMobile && (
        <header className="flex items-center gap-2 border-b border-sidebar-border bg-sidebar px-3 py-2">
          <SidebarTrigger />
          <Brand />
          <div className="ml-auto">{props.tools}</div>
        </header>
      )}
      <Sidebar>
        <SidebarHeader>
          <Brand />
          {!isMobile && props.tools}
        </SidebarHeader>
        <Navigation sections={props.sections} />
        <Account session={props.session} onSignOut={props.onSignOut} />
      </Sidebar>
      <main id="content" data-slot="page" className="admin-main" tabIndex={-1}>
        {props.children}
      </main>
    </>
  );
}

export default function Shell(props: Props) {
  return (
    <SidebarProvider>
      <Frame {...props} />
    </SidebarProvider>
  );
}
