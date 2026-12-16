// What an action did, said in a toast that any screen can raise; the toaster is fetched with the first
// one. `undo` puts an "Undo" button on it, for what can be taken back exactly.
export const notify = (message: string, undo?: () => void): Promise<void> =>
  import("./Toaster").then(({ show }) => show(message, undo));
