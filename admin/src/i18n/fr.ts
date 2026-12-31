import { messages } from "./fr-admin";
import { editor } from "./fr-editor";
import { schemas } from "./fr-schemas";
import { setCatalog } from ".";

// French, in a chunk that only its readers fetch, before the admin's own (language.ts, ADR 0103), with the
// words of signing-in-fr.ts, ai-fr.ts and content-fr.ts.
export const speakFrench = (tag: string, ...more: Record<string, string>[]) =>
  setCatalog(editor, tag, Object.assign({}, messages, schemas, ...more));
