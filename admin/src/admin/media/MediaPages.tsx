import { lazy } from "react";
import MediaHome from "./MediaHome";

// The media screens: the files, one file, or the libraries (#/media/libraries: no file has that ID).
const AssetPage = lazy(() => import("./AssetPage"));
const Libraries = lazy(() => import("./Libraries"));

export default function MediaPages({ id, canDelete }: { id?: string; canDelete: boolean }) {
  if (!id) return <MediaHome />;
  return id === "libraries" ? <Libraries /> : <AssetPage key={id} id={id} canDelete={canDelete} />;
}
