import { request, type Collection } from "./api";
import { useLoad } from "./load";
import { m } from "./messages";
import { href } from "./router";
import { SORTS } from "./sorts";
import { Heading, Pending } from "./ui";

const sortName = (sort: string) => {
  const key = SORTS[sort];
  return key ? m(key) : sort;
};

export function Collections({ canCreate }: { canCreate: boolean }) {
  const load = useLoad("collections", () =>
    // Menus and global content have screens of their own.
    request<{ collections: Collection[] }>("GET", "/collections").then((body) =>
      body.collections.filter((c) => !c.kind),
    ),
  );
  return (
    <>
      <div className="admin-head">
        <Heading>{m("collections.title")}</Heading>
        {canCreate && (
          <a href={href.newCollection} className="admin-button admin-primary">
            {m("collections.new")}
          </a>
        )}
      </div>
      {!load.data ? (
        <Pending load={load} />
      ) : load.data.length === 0 ? (
        <p className="admin-empty">{m("collections.empty")}</p>
      ) : (
        <div className="admin-table-scroll">
          <table className="admin-table">
            <thead>
              <tr>
                <th scope="col">{m("common.name")}</th>
                <th scope="col">{m("collections.url")}</th>
                <th scope="col">{m("collections.sort")}</th>
              </tr>
            </thead>
            <tbody>
              {load.data.map((c) => (
                <tr key={c.handle}>
                  <th scope="row">
                    <a href={href.entries(c.handle)}>{c.name}</a>
                    <span className="admin-data">{c.handle}</span>
                  </th>
                  <td className="admin-data">{c.url_pattern}</td>
                  <td>{sortName(c.sort)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
