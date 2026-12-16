import { Button } from "@/components/ui/button";
// The one action of a table row: its accessible name says which row it acts on.
export function RowButton(props: { label: string; text: string; onClick: () => void }) {
  return (
    <Button variant="outline" type="button" aria-label={props.label} onClick={props.onClick}>
      {props.text}
    </Button>
  );
}
