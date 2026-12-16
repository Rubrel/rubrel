import { Button } from "@/components/ui/button";
import { lazy, Suspense, useState } from "react";
import type { Listing } from "./lists/Entries";
import { m } from "./messages";

// The primary action of a list: a button that opens a dialog asking for the title. The dialog is a chunk
// of its own, fetched when the button is first pressed. Fetched with a list someone may add to.
const NewEntryDialog = lazy(() => import("./NewEntryDialog"));

export default function NewEntry({ listing }: { listing: Pick<Listing, "collection"> }) {
  // Each press opens a fresh dialog.
  const [opened, setOpened] = useState(0);
  return (
    <>
      <Button
        type="button"

        data-open
        onClick={() => setOpened(opened + 1)}
      >
        {m("entries.new")}
      </Button>
      {opened > 0 && (
        <Suspense>
          <NewEntryDialog key={opened} collection={listing.collection} />
        </Suspense>
      )}
    </>
  );
}
