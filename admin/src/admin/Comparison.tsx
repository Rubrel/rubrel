import { textOf, type Change } from "./revision-text";
import { w } from "./workflow-messages";

// Two versions side by side, the fields that differ only.

export function Comparison(props: { changes: Change[]; from: string; to: string }) {
  if (props.changes.length === 0) return <p>{w("history.same")}</p>;
  return (
    <div className="admin-comparison" tabIndex={0} role="group" aria-label={`${props.from} / ${props.to}`}>
      <table>
        <thead>
          <tr>
            <th scope="col">{w("history.field")}</th>
            <th scope="col">{props.from}</th>
            <th scope="col">{props.to}</th>
          </tr>
        </thead>
        <tbody>
          {props.changes.map((change) => (
            <tr key={change.pointer}>
              <th scope="row">{change.pointer.replace(/^\/(data\/)?|\/content$/g, "")}</th>
              <td>{textOf(change.from)}</td>
              <td>{textOf(change.to)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
