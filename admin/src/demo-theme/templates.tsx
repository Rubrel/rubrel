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

export function Home() {
  return (
    <main>
      <h1>Rubrel</h1>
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
