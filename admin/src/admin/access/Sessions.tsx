import { Table, TableHeader, TableRow, TableHead, TableCell, TableBody } from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { request } from "../api";
import { useLoad } from "../load";
import { Pending, TableCard } from "../ui";
import { dateTime, userPath, type OpenSession } from "./api";
import { m } from "./messages";
import { useAction } from "./Reauth";
import { RowButton } from "./RoleChoices";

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
        <TableCard tabIndex={0} role="group" aria-labelledby="sessions-title">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead scope="col">{m("sessions.device")}</TableHead>
                <TableHead scope="col">{m("sessions.address")}</TableHead>
                <TableHead scope="col">{m("sessions.opened")}</TableHead>
                <TableHead scope="col">{m("sessions.lastSeen")}</TableHead>
                <TableCell />
              </TableRow>
            </TableHeader>
            <TableBody>
              {load.data.map((s) => (
                <TableRow key={s.id}>
                  <TableHead scope="row">{s.user_agent || m("sessions.unknown")}</TableHead>
                  <TableCell>
                    <span className="font-mono text-xs font-normal text-muted-foreground">{s.address}</span>
                  </TableCell>
                  <TableCell>{dateTime(s.created_at)}</TableCell>
                  <TableCell>{dateTime(s.last_seen_at)}</TableCell>
                  <TableCell>
                    {s.current ? (
                      m("sessions.current")
                    ) : (
                      <RowButton
                        label={m("sessions.end.label", { date: dateTime(s.created_at) })}
                        onClick={() => end(`/${encodeURIComponent(s.id)}`)}
                        text={m("sessions.end")}
                      />
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableCard>
      )}
      {action.feedback}
      <Button variant="outline" type="button" onClick={() => end("")}>
        {m(own ? "sessions.endOthers" : "sessions.endAll")}
      </Button>
    </section>
  );
}
