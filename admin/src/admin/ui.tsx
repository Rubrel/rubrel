import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { lazy, useEffect, useId, type ComponentProps, type ReactNode } from "react";
import { messagesOf, type Loaded } from "./load";
import { m } from "./messages";

// What the screens share, built on the shadcn/ui components (ADR 0086).

type Control = { id: string; "aria-describedby"?: string };

// A labelled control with its help text.
export function Labelled(props: { label: string; help?: string; children: (control: Control) => ReactNode }) {
  const id = useId();
  const helpId = props.help ? `${id}-help` : undefined;
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <Label htmlFor={id}>{props.label}</Label>
      {props.children({ id, "aria-describedby": helpId })}
      {props.help && (
        <p id={helpId} className="text-xs text-muted-foreground">
          {props.help}
        </p>
      )}
    </div>
  );
}

// What a new entry or collection may start from, and the lock and templates of an open one. Named here, with the admin's
// shell, as a chunk that fetches another carries the list of its files.
export const TemplatePicker = lazy(() => import("./TemplatePicker"));
export const EntryTools = lazy(() => import("./entry/EntryTools"));
export const CollectionStarters = lazy(() => import("./CollectionStarters"));

export function TextField({
  label,
  help,
  onValue,
  ...input
}: {
  label: string;
  help?: string;
  onValue: (value: string) => void;
} & ComponentProps<"input">) {
  return (
    <Labelled label={label} help={help}>
      {(control) => <Input {...control} {...input} onChange={(event) => onValue(event.target.value)} />}
    </Labelled>
  );
}

export function Problems({ error }: { error: unknown }) {
  if (!error) return null;
  return (
    <Alert variant="destructive" className="w-full max-w-xl">
      <AlertDescription>
        {messagesOf(error).map((message) => (
          <p key={message}>{message}</p>
        ))}
      </AlertDescription>
    </Alert>
  );
}

// The page title of a screen: it takes the focus when the screen changes, so keyboard and screen
// reader users start there.
export function Heading({ children }: { children: string }) {
  useEffect(() => {
    document.title = `${children} · Rubrel`;
  }, [children]);
  return (
    <h1 className="font-display text-title-2 font-medium wrap-anywhere" tabIndex={-1} data-screen-title>
      {children}
    </h1>
  );
}

// The shape of what comes: a heading, then rows.
export const Loading = () => (
  <div role="status" className="flex w-full max-w-xl flex-col gap-2">
    <span className="sr-only">{m("session.loading")}</span>
    <Skeleton className="h-6 w-1/2" />
    {[1, 2, 3].map((row) => (
      <Skeleton key={row} className="h-10 w-full" />
    ))}
  </div>
);

export function Pending<T>({ load }: { load: Loaded<T> }) {
  if (load.error)
    return (
      <>
        <Problems error={load.error} />
        <Button variant="outline" onClick={load.reload}>
          {m("common.retry")}
        </Button>
      </>
    );
  return <Loading />;
}

// Nothing to show: a calm panel that says what to do next, opened by the drop cap (design system), and
// the step that does it.
export function EmptyState({ children, action }: { children: ReactNode; action?: ReactNode }) {
  return (
    <Empty className="admin-empty">
      <EmptyDescription className="first-letter:font-display first-letter:text-[56px]/[48px] first-letter:font-bold first-letter:text-lettrine">
        {children}
      </EmptyDescription>
      {action}
    </Empty>
  );
}

// A table on its own surface, scrolling sideways when the screen is too narrow for it.
export function TableCard(props: ComponentProps<"div">) {
  return <div {...props} className="w-full overflow-hidden rounded-md border bg-card" />;
}
