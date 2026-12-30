import { messages } from "./fr-admin";
import { editor } from "./fr-editor";
import { schemas } from "./fr-schemas";
import { setCatalog } from ".";

// French, in one chunk that only its readers fetch, before the admin's own (language.ts, ADR 0103).
export const speakFrench = (tag: string) => setCatalog(editor, tag, { ...messages, ...schemas });
