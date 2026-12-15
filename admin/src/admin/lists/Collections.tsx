import { request, type Collection } from "../api";
import { useLoad } from "../load";
import { m } from "../messages";
import { href } from "../router";
import { SORTS } from "../sorts";
import { Pending } from "../ui";
import { l } from "./words";
import { PageHead } from "./PageHead";
import "./table.css";

const sortName = (sort: string) => {
  const key = SORTS[sort];
  return key ? m(key) : sort;
};

export default function Collections({ canCreate }: { canCreate: boolean }) {
  const load = useLoad("collections", () =>
    // Menus and global content have screens of their own.
    request<{ collections: Collection[] }>("GET", "/collections").then((body) =>
      body.collections.filter((c) => !c.kind),
    ),
  );
  return (
    <>
      <PageHead
        title={l("collections.title")}
        hint={l("collections.hint")}
        count={load.data && l("collections.count", { count: load.data.length })}
      >
        {canCreate && (
          <a href={href.newCollection} className="admin-button admin-primary">
            {m("collections.new")}
          </a>
        )}
      </PageHead>
      {!load.data ? (
        <Pending load={load} />
      ) : load.data.length === 0 ? (
        <p className="admin-empty">{l("collections.empty")}</p>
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
                    <span className="admin-path">{c.handle}</span>
                  </th>
                  <td className="admin-data">{c.url_pattern}</td>
                  <td>
                    {sortName(c.sort)}
                    {c.classification && <span className="admin-path">{l("collections.terms")}</span>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
