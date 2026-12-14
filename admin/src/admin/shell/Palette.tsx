import { Command as Cmdk } from "cmdk";
import { useEffect, useEffectEvent, useState } from "react";
import { Modal } from "../../editor/Modal";
import { useLoad } from "../load";
import {
  actionCommands,
  loadCollections,
  matching,
  screenCommands,
  searchContent,
  type Command,
  type Found,
} from "./commands";
import { s } from "./messages";
import type { ToolsProps } from "./Tools";

// Spec: F-RECH-01, ADR 0056: search and actions across the admin, on shadcn's Command (cmdk).

// The content matching what is typed, asked for after a pause; a late answer to an older word is dropped.
function useContent(typed: string, search: (typed: string) => Promise<Found>) {
  const [answer, setAnswer] = useState<Found & { typed: string }>({ typed: "", results: [], failed: false });
  const word = typed.trim();
  const wanted = word.length >= 2 ? word : "";
  const run = useEffectEvent(search);
  useEffect(() => {
    if (!wanted) return;
    let current = true;
    const timer = setTimeout(() => {
      void run(wanted).then((found) => current && setAnswer({ ...found, typed: wanted }));
    }, 200);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [wanted]);
  const fresh = answer.typed === wanted;
  return {
    pending: wanted !== "" && !fresh,
    results: wanted && fresh ? answer.results : [],
    failed: wanted !== "" && fresh && answer.failed,
  };
}

function Group(props: { title: string; commands: Command[]; onRun: (command: Command) => void }) {
  if (props.commands.length === 0) return null;
  return (
    <Cmdk.Group heading={props.title}>
      {props.commands.map((command) => (
        <Cmdk.Item key={command.id} value={command.id} onSelect={() => props.onRun(command)}>
          <span>{command.label}</span>
          {command.hint && <span className="shell-hint">{command.hint}</span>}
        </Cmdk.Item>
      ))}
    </Cmdk.Group>
  );
}

type Props = ToolsProps & { onClose: () => void; onHelp: () => void };

export default function Palette(props: Props) {
  const [typed, setTyped] = useState("");
  const load = useLoad("palette", loadCollections);
  const collections = load.data ?? [];
  // Asked again once the collections are here, for what was typed before.
  const found = useContent(load.data ? typed : "", (word) =>
    searchContent(props.session.permissions, collections, word),
  );
  const go = matching(screenCommands(props, collections), typed);
  const actions = matching(actionCommands(props, collections), typed);
  const count = go.length + actions.length + found.results.length;
  const busy = !load.data && !load.error ? true : found.pending;
  const run = (command: Command) => {
    // Help takes the palette's place; closing first would undo it.
    if (command.id !== "help") props.onClose();
    command.run();
  };
  return (
    <Modal className="shell-palette" label={s("palette.label")} onClose={props.onClose}>
      <Cmdk label={s("palette.input")} shouldFilter={false} loop>
        <div className="shell-palette-head">
          <Cmdk.Input
            className="shell-input"
            placeholder={s("palette.input")}
            value={typed}
            onValueChange={setTyped}
          />
          <button type="button" className="admin-button" onClick={props.onClose}>
            {s("palette.close")}
          </button>
        </div>
        <Cmdk.List className="shell-list" label={s("palette.label")}>
          {!busy && <Cmdk.Empty className="shell-empty">{s("palette.empty")}</Cmdk.Empty>}
          <Group title={s("palette.content")} commands={found.results} onRun={run} />
          <Group title={s("palette.go")} commands={go} onRun={run} />
          <Group title={s("palette.actions")} commands={actions} onRun={run} />
        </Cmdk.List>
      </Cmdk>
      <p role="status" className="shell-status">
        {busy ? s("palette.searching") : typed ? s("palette.found", { count }) : ""}
        {(found.failed || !!load.error) && ` ${s("palette.failed")}`}
      </p>
    </Modal>
  );
}
