import { useLoad } from "../load";
import { m as common } from "../messages";
import { href } from "../router";
import { Heading, Pending } from "../ui";
import { listRoles } from "./api";
import { m } from "./messages";

export default function RolesScreen() {
  const roles = useLoad("roles", listRoles);
  return (
    <>
      <div className="admin-head">
        <Heading>{m("roles.title")}</Heading>
        <a href={href.access("roles", "+")} className="admin-button admin-primary">
          {m("roles.new")}
        </a>
      </div>
      {!roles.data ? (
        <Pending load={roles} />
      ) : (
        <div className="admin-table-scroll" tabIndex={0} role="group" aria-label={m("roles.title")}>
          <table className="admin-table">
            <thead>
              <tr>
                <th scope="col">{common("common.name")}</th>
                <th scope="col">{m("roles.kind")}</th>
                <th scope="col">{m("roles.accounts")}</th>
              </tr>
            </thead>
            <tbody>
              {roles.data.map((r) => (
                <tr key={r.handle}>
                  <th scope="row">
                    <a href={href.access("roles", r.handle)}>{r.name}</a>
                    <span className="admin-data">{r.handle}</span>
                  </th>
                  <td>{m(r.for_agents ? "roles.agents" : "roles.people")}</td>
                  <td>{r.accounts}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
