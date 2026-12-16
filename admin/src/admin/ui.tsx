import { useEffect, useId, type InputHTMLAttributes, type ReactNode } from "react";
import { messagesOf, type Loaded } from "./load";
import { m } from "./messages";

// The few controls the screens share, on native elements and the design tokens (admin.css).

type Control = { id: string; "aria-describedby"?: string };

// A labelled control with its help text.
export function Labelled(props: { label: string; help?: string; children: (control: Control) => ReactNode }) {
  const id = useId();
  const helpId = props.help ? `${id}-help` : undefined;
  return (
    <div className="admin-field">
      <label htmlFor={id}>{props.label}</label>
      {props.children({ id, "aria-describedby": helpId })}
      {props.help && (
        <p id={helpId} className="admin-help">
          {props.help}
        </p>
      )}
    </div>
  );
}

export function TextField({
  label,
  help,
  onValue,
  ...input
}: {
  label: string;
  help?: string;
  onValue: (value: string) => void;
} & InputHTMLAttributes<HTMLInputElement>) {
  return (
    <Labelled label={label} help={help}>
      {(control) => (
        <input
          {...control}
          {...input}
          className="admin-input"
          onChange={(event) => onValue(event.target.value)}
        />
      )}
    </Labelled>
  );
}

export function Problems({ error }: { error: unknown }) {
  if (!error) return null;
  return (
    <div role="alert" className="admin-problem">
      {messagesOf(error).map((message) => (
        <p key={message}>{message}</p>
      ))}
    </div>
  );
}

// The page title of a screen: it takes the focus when the screen changes, so keyboard and screen
// reader users start there.
export function Heading({ children }: { children: string }) {
  useEffect(() => {
    document.title = `${children} · Rubrel`;
  }, [children]);
  return (
    <h1 className="admin-title" tabIndex={-1} data-screen-title>
      {children}
    </h1>
  );
}

export const Loading = () => (
  <p role="status" className="admin-loading">
    {m("session.loading")}
  </p>
);

export function Pending<T>({ load }: { load: Loaded<T> }) {
  if (load.error)
    return (
      <>
        <Problems error={load.error} />
        <button type="button" className="admin-button" onClick={load.reload}>
          {m("common.retry")}
        </button>
      </>
    );
  return <Loading />;
}
