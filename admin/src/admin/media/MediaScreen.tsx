import { lazy, Suspense } from "react";
import { href } from "../router";
import { mm } from "./media-messages";

// Spec: F-MED-01, F-MED-03, F-MED-05, F-MED-06, ADR-0049: the media library of the admin.
const MediaPages = lazy(() => import("./MediaPages"));

export default function MediaScreen({ id, canDelete }: { id?: string; canDelete: boolean }) {
  return (
    <>
      {id && <a href={href.media}>{mm("media.back")}</a>}
      <Suspense fallback={null}>
        <MediaPages id={id} canDelete={canDelete} />
      </Suspense>
    </>
  );
}
