import {
  Blocks,
  documents,
  type LanguageLink,
  type ListItem,
  type MenuItem,
  type View,
} from "../theme/server";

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

// The languages of the page, each under its own name and pronounced as such.
function Languages({ items }: { items: LanguageLink[] }) {
  return (
    <nav aria-label="Languages">
      <ul>
        {items.map((language) => (
          <li key={language.locale}>
            <a
              href={language.url}
              lang={language.locale}
              hrefLang={language.locale}
              aria-current={language.current ? "true" : undefined}
            >
              {language.name}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  );
}

function Header({ view }: { view: View }) {
  const menu = view.menus?.header ?? [];
  const languages = view.languages ?? [];
  if (menu.length + languages.length === 0) return null;
  return (
    <header className="site-header">
      {menu.length > 0 && (
        <nav aria-label="Main">
          <Links items={menu} />
        </nav>
      )}
      {languages.length > 0 && <Languages items={languages} />}
    </header>
  );
}

// The "header" menu above the page; the "site" global and the "footer" menu below it (F-CONT-07).
function Page({ view, children }: { view: View; children: React.ReactNode }) {
  const footer = view.menus?.footer;
  const note = view.globals?.site?.text;
  const text = typeof note === "string" ? note : "";
  return (
    <>
      <Header view={view} />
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

function EntryLinks({ items }: { items: ListItem[] }) {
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

function List({ view }: { view: View }) {
  const items = view.list?.items ?? [];
  return items.length > 0 ? <EntryLinks items={items} /> : <p>Nothing is published here yet.</p>;
}

// An entry's title and its documents.
function Article({ view }: { view: View }) {
  const title = view.entry?.fields.title;
  return (
    <article className="rubrel-content">
      {typeof title === "string" && title !== "" && <h1>{title}</h1>}
      {documents(view.entry?.fields).map((doc, i) => (
        <Blocks key={i} doc={doc} />
      ))}
    </article>
  );
}

function Related({ view }: { view: View }) {
  if (!view.related?.length) return null;
  return (
    <section className="rubrel-content" aria-label="Related">
      <h2>Related</h2>
      <EntryLinks items={view.related} />
    </section>
  );
}

// The neighbours of a page of a list.
function Pagination({ view }: { view: View }) {
  const { previousUrl, nextUrl } = view.list ?? {};
  if (!previousUrl && !nextUrl) return null;
  return (
    <nav aria-label="Pagination">
      {previousUrl && <a href={previousUrl}>Newer entries</a>}{" "}
      {nextUrl && <a href={nextUrl}>Older entries</a>}
    </nav>
  );
}

export function Entry({ view }: { view: View }) {
  return (
    <Page view={view}>
      <main>
        <Article view={view} />
        <Related view={view} />
      </main>
    </Page>
  );
}

// The page of a term (F-CONT-06): its content and what is tagged with it. The later pages of the list say
// which term it is and leave its content to the first one.
export function Term({ view }: { view: View }) {
  return (
    <Page view={view}>
      <main>
        {view.list?.previousUrl ? (
          <div className="rubrel-content">
            <h1>{view.list.title}</h1>
          </div>
        ) : (
          <Article view={view} />
        )}
        <section className="rubrel-content" aria-label="Entries">
          <h2>Entries</h2>
          <List view={view} />
          <Pagination view={view} />
        </section>
        <Related view={view} />
      </main>
    </Page>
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
  return (
    <Page view={view}>
      <main>
        <div className="rubrel-content">
          <h1>{view.list?.title}</h1>
          <List view={view} />
          <Pagination view={view} />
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

// The search page (F-RECH-02): a plain GET form and links, so it works without scripts. The label is
// visible, the count is in the text and the facets are links, with the current one marked.
export function Search({ view }: { view: View }) {
  const search = view.search;
  if (!search) return null;
  return (
    <Page view={view}>
      <main>
        <div className="rubrel-content">
          <h1>Search</h1>
          <form role="search" method="get" action={search.action} className="search-form">
            <label htmlFor="search-q">Search this site</label>
            <input id="search-q" type="search" name="q" defaultValue={search.query} />
            <button type="submit">Search</button>
          </form>
          {search.searched && <SearchResults search={search} />}
        </div>
      </main>
    </Page>
  );
}

function SearchResults({ search }: { search: NonNullable<View["search"]> }) {
  const { total, query, hits, facets, previousUrl, nextUrl } = search;
  return (
    <section aria-labelledby="search-results">
      <h2 id="search-results">
        {total === 0 ? "No results" : total === 1 ? "1 result" : `${total} results`}
      </h2>
      <p>
        {total === 0
          ? `Nothing matches “${query}”. Check the spelling or try other words.`
          : search.fuzzy
            ? `No page has “${query}”. These are close matches.`
            : `For “${query}”.`}
      </p>
      {facets && facets.length > 0 && (
        <nav aria-label="Filter by collection">
          <ul className="search-facets">
            {facets.map((f) => (
              <li key={f.url}>
                <a href={f.url} aria-current={f.current ? "true" : undefined}>
                  {`${f.name} (${f.count})`}
                </a>
              </li>
            ))}
          </ul>
        </nav>
      )}
      <ol className="search-results">
        {hits.map((hit) => (
          <li key={hit.url}>
            <h3>
              <a href={hit.url}>{hit.title}</a>
            </h3>
            {hit.snippet && hit.snippet.length > 0 && (
              <p>
                {hit.snippet.map((part, i) =>
                  part.match ? <mark key={i}>{part.text}</mark> : <span key={i}>{part.text}</span>,
                )}
              </p>
            )}
            <small>{hit.collection}</small>
          </li>
        ))}
      </ol>
      {(previousUrl || nextUrl) && (
        <nav aria-label="Pagination">
          {previousUrl && <a href={previousUrl}>Previous results</a>}{" "}
          {nextUrl && <a href={nextUrl}>More results</a>}
        </nav>
      )}
    </section>
  );
}
