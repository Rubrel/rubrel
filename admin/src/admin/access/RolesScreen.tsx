import { buttonVariants } from "@/components/ui/button-variants";
import { Table, TableHeader, TableRow, TableHead, TableBody, TableCell } from "@/components/ui/table";
import { useLoad } from "../load";
import { m as common } from "../messages";
import { href } from "../router";
import { Heading, Pending, TableCard } from "../ui";
import { listRoles } from "./api";
import { m } from "./messages";

export default function RolesScreen() {
  const roles = useLoad("roles", listRoles);
  return (
    <>
      <div className="flex w-full flex-wrap items-center justify-between gap-x-4 gap-y-3">
        <Heading>{m("roles.title")}</Heading>
        <a href={href.access("roles", "+")} className={buttonVariants()}>
          {m("roles.new")}
        </a>
      </div>
      {!roles.data ? (
        <Pending load={roles} />
      ) : (
        <TableCard tabIndex={0} role="group" aria-label={m("roles.title")}>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead scope="col">{common("common.name")}</TableHead>
                <TableHead scope="col">{m("roles.kind")}</TableHead>
                <TableHead scope="col">{m("roles.accounts")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {roles.data.map((r) => (
                <TableRow key={r.handle}>
                  <TableHead scope="row">
                    <a href={href.access("roles", r.handle)}>{r.name}</a>
                    <span className="font-mono text-xs font-normal text-muted-foreground">{r.handle}</span>
                  </TableHead>
                  <TableCell>{m(r.for_agents ? "roles.agents" : "roles.people")}</TableCell>
                  <TableCell>{r.accounts}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableCard>
      )}
    </>
  );
}
