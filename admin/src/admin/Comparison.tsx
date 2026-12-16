import { Table, TableHeader, TableRow, TableHead, TableBody, TableCell } from "@/components/ui/table";
import { textOf, type Change } from "./revision-text";
import { w } from "./workflow-messages";

// Two versions side by side, the fields that differ only.

export function Comparison(props: { changes: Change[]; from: string; to: string }) {
  if (props.changes.length === 0) return <p>{w("history.same")}</p>;
  return (
    <div className="admin-comparison" tabIndex={0} role="group" aria-label={`${props.from} / ${props.to}`}>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead scope="col">{w("history.field")}</TableHead>
            <TableHead scope="col">{props.from}</TableHead>
            <TableHead scope="col">{props.to}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {props.changes.map((change) => (
            <TableRow key={change.pointer}>
              <TableHead scope="row">{change.pointer.replace(/^\/(data\/)?|\/content$/g, "")}</TableHead>
              <TableCell>{textOf(change.from)}</TableCell>
              <TableCell>{textOf(change.to)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}
