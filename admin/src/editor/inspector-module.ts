import { lazyModule } from "./lazy-module";

// The settings sidebar (Inspector.tsx) with its form, in a chunk of its own (ADR 0042, milestone 1 of
// docs/specs/Block-styles.md): BlockEditor starts fetching it with its own chunk and shows the
// sidebar's frame until it is there.
// The form is a chunk of its own, fetched with the sidebar's, so it is there when a block is selected.
const FORM = lazyModule(() => import("./InspectorForm"));
export const INSPECTOR = lazyModule(() =>
  Promise.all([import("./Inspector"), FORM.load()]).then(([inspector]) => inspector),
);
export { FORM };
