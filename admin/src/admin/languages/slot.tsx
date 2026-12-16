import { lazy, Suspense, type ComponentProps } from "react";

// The languages of an entry, for the screens that edit one. A module of its own, so that the screens
// only carry the place where it goes.
const Translations = lazy(() => import("./Translations"));

export function TranslationsSlot(props: ComponentProps<typeof Translations>) {
  return (
    <Suspense>
      <Translations {...props} />
    </Suspense>
  );
}
