import { request } from "../api";
import { useLoad } from "../load";
import { Pending } from "../ui";
import { dateTime, userPath, type OpenSession } from "./api";
import { m } from "./messages";
import { useAction } from "./Reauth";
import { RowButton } from "./RowButton";

export function Sessions({ user, own }: { user: string; own: boolean }) {
  const path = `${userPath(user)}/sessions`;
  const load = useLoad(path, () => request<{ sessions: OpenSession[] }>("GET", path).then((b) => b.sessions));
  const action = useAction();
  const end = (suffix: string) =>
    action.run(async () => {
      await request("DELETE", path + suffix);
      load.reload();
    });
  return (
    <section className="admin-section" aria-labelledby="sessions-title">
      <h2 id="sessions-title">{m("sessions.title")}</h2>
      {!load.data ? (
        <Pending load={load} />
      ) : (
        <div className="admin-table-scroll" tabIndex={0} role="group" aria-labelledby="sessions-title">
          <table className="admin-table">
            <thead>
              <tr>
                <th scope="col">{m("sessions.device")}</th>
                <th scope="col">{m("sessions.address")}</th>
                <th scope="col">{m("sessions.opened")}</th>
                <th scope="col">{m("sessions.lastSeen")}</th>
                <td />
              </tr>
            </thead>
            <tbody>
              {load.data.map((s) => (
                <tr key={s.id}>
                  <th scope="row">{s.user_agent || m("sessions.unknown")}</th>
                  <td>
                    <span className="admin-data">{s.address}</span>
                  </td>
                  <td>{dateTime(s.created_at)}</td>
                  <td>{dateTime(s.last_seen_at)}</td>
                  <td>
                    {s.current ? (
                      m("sessions.current")
                    ) : (
                      <RowButton
                        label={m("sessions.end.label", { date: dateTime(s.created_at) })}
                        onClick={() => end(`/${encodeURIComponent(s.id)}`)}
                        text={m("sessions.end")}
                      />
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {action.feedback}
      <button type="button" className="admin-button" onClick={() => end("")}>
        {m(own ? "sessions.endOthers" : "sessions.endAll")}
      </button>
    </section>
  );
}
