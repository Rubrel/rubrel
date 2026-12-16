// The confirmation dialog, fetched when something first needs one.
export const confirmAction = (question: string): Promise<boolean> =>
  import("./confirm-dialog").then(({ ask }) => ask(question));
