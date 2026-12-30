import type { MediaKind } from "./types";

// What a file chooser offers for each kind; anything for a plain file.
export const ACCEPT: Partial<Record<MediaKind, string>> = {
  image: "image/jpeg,image/png,image/gif,image/webp",
  video: "video/mp4,video/webm",
  audio: "audio/mpeg,audio/mp4,audio/ogg",
  captions: ".vtt,text/vtt",
};
