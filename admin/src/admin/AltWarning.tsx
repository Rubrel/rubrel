import { useEffect, useState } from "react";
import { format } from "../i18n";
import { undescribedImages } from "./alt-text";
import { request } from "./api";

// Spec: F-EDIT-03, F-MED-06: what the publication dialog says of images without an alternative text.
// It warns and blocks nothing. A chunk of its own, fetched with the dialog.

const en = {
  missing:
    "Images without alternative text: {count}. People who cannot see them will not know what they show. Add it in each image’s settings or in the media library, or mark the image as decorative. You can still publish.",
};

// The library's own text describes an image whose block has none. A file that cannot be read is
// counted: nothing says it is described.
const described = (id: string) =>
  request<{ alt?: string }>("GET", `/assets/${encodeURIComponent(id)}`).then(
    (asset) => !!asset.alt?.trim(),
    () => false,
  );

async function missing(data: unknown) {
  const images = undescribedImages(data);
  const assets = [...new Set(images)];
  const answers = await Promise.all(assets.map(described));
  const known = new Set(assets.filter((_, i) => answers[i]));
  return images.filter((id) => !known.has(id)).length;
}

export default function AltWarning({ data }: { data: unknown }) {
  const [count, setCount] = useState(0);
  useEffect(() => void missing(data).then(setCount), [data]);
  // The region is there before its text, so that the text is announced.
  return (
    <p role="status" className="admin-alt-warning">
      {count > 0 && format(en.missing, { count })}
    </p>
  );
}
