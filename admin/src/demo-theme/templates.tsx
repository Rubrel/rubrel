import { Blocks, documents, type View } from "../theme/server";

// The demo theme's page templates, rendered on the server only.

export function Entry({ view }: { view: View }) {
  const title = view.entry?.fields.title;
  return (
    <main>
      <article className="rubrel-content">
        {typeof title === "string" && title !== "" && <h1>{title}</h1>}
        {documents(view.entry?.fields).map((doc, i) => (
          <Blocks key={i} doc={doc} />
        ))}
      </article>
    </main>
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
    <main>
      <div className="rubrel-content">
        <h1>{view.list?.title || "Rubrel"}</h1>
        {view.list?.description && <p>{view.list.description}</p>}
        <List view={view} />
      </div>
    </main>
  );
}

export function Index({ view }: { view: View }) {
  const { previousUrl, nextUrl } = view.list ?? {};
  return (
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
  );
}

export function NotFound() {
  return (
    <main>
      <h1>Page not found</h1>
    </main>
  );
}
