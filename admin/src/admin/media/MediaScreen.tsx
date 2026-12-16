import { lazy, Suspense } from "react";
import { go, href } from "../router";
import { Heading } from "../ui";
import { MediaBrowser } from "./MediaBrowser";
import { mm } from "./messages";

// Spec: F-MED-01, F-MED-03, F-MED-05, F-MED-06, ADR-0049: the media library of the admin.
const AssetDetail = lazy(() => import("./AssetDetail"));

export default function MediaScreen({ id, canDelete }: { id?: string; canDelete: boolean }) {
  if (id) {
    return (
      <>
        <a href={href.media}>{mm("media.back")}</a>
        <Suspense fallback={null}>
          <AssetDetail key={id} id={id} canDelete={canDelete} />
        </Suspense>
      </>
    );
  }
  return (
    <>
      <Heading>{mm("media.title")}</Heading>
      <MediaBrowser pasteAnywhere onSelect={(asset) => go(href.asset(asset.id))} />
    </>
  );
}
