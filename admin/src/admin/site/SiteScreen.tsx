import MenuEditor from "./MenuEditor";
import { GlobalContent, SiteContent, type SingleKind } from "./SiteContent";

// The menus and the global content of the site (F-CONT-07), in one chunk fetched on the first visit.

type Props = { kind: SingleKind; handle?: string; canModel: boolean };

export default function SiteScreen({ kind, handle, canModel }: Props) {
  // The lists have their title already: the shell draws it, so that the focus finds it at once.
  if (!handle) return <SiteContent key={kind} kind={kind} canCreate={canModel} />;
  return kind === "menu" ? (
    <MenuEditor key={handle} handle={handle} />
  ) : (
    <GlobalContent key={handle} handle={handle} canModel={canModel} />
  );
}
