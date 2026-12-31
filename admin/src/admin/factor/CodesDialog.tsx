import { SecretDialog } from "../access/Secret";
import { w } from "./factor-words";

export function CodesDialog({ codes, onClose }: { codes: string[]; onClose: () => void }) {
  if (codes.length === 0) return null;
  return (
    <SecretDialog
      title={w("codes.title")}
      help={w("codes.help")}
      value={codes.join("\n")}
      onClose={onClose}
    />
  );
}
