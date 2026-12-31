import { format, type Values } from "../../i18n";

// The screen of the modules and the extension points (ADR 0100): a catalog of its own, loaded with it.
export const en = {
  "extensions.intro":
    "Modules are compiled into this server. A module you accept runs with everything the server can reach: accept only code you trust.",
  "extensions.modules": "Modules",
  "extensions.modules.empty": "No module is compiled into this server.",
  "extensions.version": "Version {version}",
  "extensions.core": "Part of Rubrel, always on",
  "extensions.state.active": "Running",
  "extensions.state.pending": "Waiting for acceptance",
  "extensions.state.changed": "Stopped: it does more than was accepted",
  "extensions.restart": "The change of service takes effect the next time the server starts.",
  "extensions.failures":
    "Failures on this server since it started: {n}. The audit log and the server's logs say more.",
  "extensions.accepted": "Accepted on {date}",
  "extensions.does": "What it does",
  "extensions.new": "not accepted yet",
  "extensions.accept": "Accept",
  "extensions.accept.label": "Accept {name}",
  "extensions.accept.confirm":
    "Accept everything {name} does? It starts at once, with everything the server can reach.",
  "extensions.withdraw": "Stop",
  "extensions.withdraw.label": "Stop {name}",
  "extensions.withdraw.confirm": "Stop {name}? What it checks or changes is left out at once.",
  "extensions.kind.listen": "Is told of an event",
  "extensions.kind.filter": "Changes a value",
  "extensions.kind.intercept": "Can refuse an operation",
  "extensions.kind.replace": "Replaces a service",
  "extensions.kind.action": "Adds an action",
  "extensions.kind.task": "Runs a task in the background",
  "extensions.kind.help": "Writes a help text",
  "extensions.points": "Extension points",
  "extensions.points.help": "Where a module can attach its code in this version.",
  "extensions.point": "Identifier",
  "extensions.point.kind": "What a module may do",
  "extensions.point.doc": "What it is",
};

export type ExtensionKey = keyof typeof en;

export const m = (key: ExtensionKey, values?: Values) => format(en[key], values);

// A server newer than this page may know a kind it does not: it shows as it is.
export const kindName = (kind: string) =>
  `extensions.kind.${kind}` in en ? m(`extensions.kind.${kind}` as ExtensionKey) : kind;
