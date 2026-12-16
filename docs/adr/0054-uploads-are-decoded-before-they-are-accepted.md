# 0054. Uploaded images are decoded before they are accepted

- Status: Proposed
- Date: 2026-12-14
- Deciders: Olivier
- Target version: MVP
- Refines: [0049](0049-media-library-uploads-renditions-and-serving.md)

## Context

An upload was checked on its head alone: type and dimensions. An image with a bad checksum or cut
short was accepted, and every rendition of it then answered 500.

## Decision

- Every pixel of an image is decoded before anything reaches the storage, after the pixel limit is
  checked. One upload is decoded at a time, so that its memory (hundreds of megabytes at 50
  megapixels) is not multiplied by the number of uploads.
- An animated WebP is refused: the built-in renderer cannot decode one.
- An animated GIF is checked on its first frame, the one the built-in renderer shows. Decoding every
  frame would take memory no limit bounds.

## Consequences

- Sites with imgproxy lose animated WebP, which imgproxy could have rendered.
- Images accepted before stay as they are.
- A JPEG that browsers tolerate and Go's decoder does not is now refused at upload instead of failing
  later.
