# 0026. Media: imgproxy, tusd and Uppy

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `Editing and rendering › Media`

## Context

Media must be transformed on the fly and uploaded in a resumable way, up to 2 GB (F-MED-01).

## Decision

imgproxy for transformations; tusd + Uppy for resumable upload.

## Consequences

- imgproxy is a separate service, served through URLs signed by the CMS.
- Handling of uploaded files: sensitive zone.
