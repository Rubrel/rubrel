import { Blocks, documents, type MenuItem, type View } from "../theme/server";

// The demo theme's page templates, rendered on the server only.

function Links({ items }: { items: MenuItem[] }) {
  return (
    <ul>
      {items.map((item, i) => (
        <li key={i}>
          {item.url ? (
            <a href={item.url} aria-current={item.current ? "page" : undefined}>
              {item.label}
            </a>
          ) : (
            <span>{item.label}</span>
          )}
          {item.children && <Links items={item.children} />}
        </li>
      ))}
    </ul>
  );
}

// The "header" menu above the page; the "site" global and the "footer" menu below it (F-CONT-07).
function Page({ view, children }: { view: View; children: React.ReactNode }) {
  const { header, footer } = view.menus ?? {};
  const note = view.globals?.site?.text;
  const text = typeof note === "string" ? note : "";
  return (
    <>
      {header && header.length > 0 && (
        <header className="site-header">
          <nav aria-label="Main">
            <Links items={header} />
          </nav>
        </header>
      )}
      {children}
      {(text !== "" || (footer && footer.length > 0)) && (
        <footer className="site-footer">
          {footer && footer.length > 0 && (
            <nav aria-label="Footer">
              <Links items={footer} />
            </nav>
          )}
          {text !== "" && <p>{text}</p>}
        </footer>
      )}
    </>
  );
}

export function Entry({ view }: { view: View }) {
  const title = view.entry?.fields.title;
  return (
    <Page view={view}>
      <main>
        <article className="rubrel-content">
          {typeof title === "string" && title !== "" && <h1>{title}</h1>}
          {documents(view.entry?.fields).map((doc, i) => (
            <Blocks key={i} doc={doc} />
          ))}
        </article>
      </main>
    </Page>
  );
}

function List({ view }: { view: View }) {
  const items = view.list?.items ?? [];
  if (items.length === 0) return <p>Nothing is published here yet.</p>;
  return (
    <ul className="page-list">
      {items.map((item) => (
        <li key={item.url}>
          <a href={item.url}>{item.title}</a>
          {item.description && <p>{item.description}</p>}
        </li>
      ))}
    </ul>
  );
}

export function Home({ view }: { view: View }) {
  return (
    <Page view={view}>
      <main>
        <div className="rubrel-content">
          <h1>{view.list?.title || "Rubrel"}</h1>
          {view.list?.description && <p>{view.list.description}</p>}
          <List view={view} />
        </div>
      </main>
    </Page>
  );
}

export function Index({ view }: { view: View }) {
  const { previousUrl, nextUrl } = view.list ?? {};
  return (
    <Page view={view}>
      <main>
        <div className="rubrel-content">
          <h1>{view.list?.title}</h1>
          <List view={view} />
          {(previousUrl || nextUrl) && (
            <nav aria-label="Pagination">
              {previousUrl && <a href={previousUrl}>Newer entries</a>}{" "}
              {nextUrl && <a href={nextUrl}>Older entries</a>}
            </nav>
          )}
        </div>
      </main>
    </Page>
  );
}

export function NotFound({ view }: { view: View }) {
  return (
    <Page view={view}>
      <main>
        <h1>Page not found</h1>
      </main>
    </Page>
  );
}
