import file from "../../../../core/blocks/schemas/file.schema.json";
import gallery from "../../../../core/blocks/schemas/gallery.schema.json";
import image from "../../../../core/blocks/schemas/image.schema.json";
import { localizeSchema } from "../../i18n";
import type { BlockEditorProps, BlockRegistry } from "../../editor";
import { mediaLibrary as host } from "../api";

// Spec: F-MED-01, F-MED-03, ADR-0049: the media blocks of the admin's editor and the library they
// choose from. The picker and the upload are fetched when first used.

export function addMedia(
  registry: BlockRegistry,
  players: unknown[] = [],
): NonNullable<BlockEditorProps["media"]> {
  for (const schema of [image, gallery, file, ...players]) registry.register(localizeSchema(schema));
  return {
    pick: (kind) => host().then((library) => library.pick(kind)),
    get: (id) => host().then((library) => library.get(id)),
    embed: (url) => host().then((library) => library.describe(url)),
    upload: (source) => host().then((library) => library.upload(source)),
  };
}
