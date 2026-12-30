# 0102. Players, embeds and the content security policy

- Status: Proposed
- Date: 2026-12-30
- Deciders: Olivier (delegated to the implementing agent, "in the best interest of users, security, performance and quality"; to confirm)
- Target version: MVP
- Source: F-EDIT-01, F-MED-01, F-MED-03; ADR 0010, 0012, 0037, 0049, 0051, 0077
- Migration: none

## Context

F-EDIT-01 lists rich media among the blocks of the editor. Two things were left undecided: which uploaded files a
page may play, and how a page shows a video hosted elsewhere without opening its content security policy, or
telling another company who reads it.

## Decision

### Players for the library's own files

- **Blocks `video` and `audio`** hold the ID of a file of the media library, resolved by Go like an image's
  (ADR 0049). A file of another kind shows nothing.
- They print the browser's own `<video>` and `<audio>` with their controls: no player library, no script.
- **Nothing plays by itself, and there is no setting for it.** A recording that starts alone talks over a screen
  reader (WCAG 1.4.2) and costs data nobody asked for. With a still image a video loads nothing before it is
  played; without one, only its metadata. A video keeps the room of its format, so the page does not move.
- **Captions** are a WebVTT file of the library, in the language of the page, shown from the start. The player always
  has a name.
- **Upload.** The allowlist gains MP3, M4A, Ogg (Opus and Vorbis) and WebVTT, recognised from their content as the
  others are: two consecutive frames for an MP3 without a tag, the codec of the first page for Ogg, the signature for
  WebVTT. They are served with the sandbox policy and `nosniff`.
- Browsers read captions across origins only with permission, and media may live on their own origin
  (`RUBREL_MEDIA_URL`). So video, audio and captions answer `Access-Control-Allow-Origin: *`. The address already is
  the access, and no cookie is read. Images and documents do not answer it.
- **Policy**: `media-src` is the site and the media origins, as `img-src` is.

### Embeds from other sites

- **An allowlist of providers, written in the code**: YouTube (through `youtube-nocookie.com`) and Vimeo
  (with `dnt=1`), the two with a mode that tracks less. A provider is a pattern of addresses, the origin of its player and the address of its oEmbed
  document. An address typed by an editor is matched, and the player's address is built from the video's
  identifier alone: nothing an editor types reaches an `iframe` as it is.
- **An administrator turns providers on; none is by default.** Showing a provider to visitors is the site's decision
  about their privacy. An embed whose provider is off, or whose address no provider
  has, is a link to the page of the video.
- **Nothing is asked of the provider before a click.** The page shows the title, an optional still image from the
  site's own library, a button and a link to the provider's page. The button puts the player in place. Without
  scripts, the link remains.
- **The frame is sandboxed**: `allow-scripts allow-same-origin allow-presentation`, so it can neither navigate the page,
  open a window, submit a form nor start a download. `allow-same-origin` gives the player its own origin, never the
  site's. `allow` names full screen, picture in picture, encrypted media and autoplay: the visitor has just asked for
  the video. The referrer is the site's origin only, which YouTube requires.
- **`frame-src` holds the players a page needs, among the providers turned on.** A page without an embed keeps
  `default-src 'none'`. The origins travel with the cached page among its tags, and changing the settings purges the
  pages with embeds.
- **oEmbed is read by the server, only to offer a title to the editor**: through the outgoing request guard
  (ADR 0077), from the provider's fixed address, for people who may write content, with a short timeout and a
  bounded cache in memory. Only the title is kept, as text. The HTML that oEmbed offers is never used. A page never
  waits for a provider.

## Consequences

- A site that never turns a provider on keeps the strictest policy, and its readers are known to nobody else.
- Adding a provider is a change of code, with its review: the pattern of its addresses decides what may be framed.
- Browsers read MP3, M4A and Ogg differently (Safari learned Ogg late): one file per block, no fallback sources.
- A captions file is not asked for at publication. Making it required is an owner's decision, as ADR 0049 did for the
  alternative text of images.
- Sensitive zones: handling of uploaded files, data sent outside.

## Alternatives considered

| Option | Why not |
| --- | --- |
| A free `iframe` or HTML block | Any site could be framed, and the policy would have to allow it: no allowlist left |
| The provider's `<iframe>` in the page, loaded lazily | It tells the provider about every visitor who scrolls, before any choice |
| The provider's own thumbnail in the facade | A request to the provider, or a copy of a picture whose rights are unknown |
| Dailymotion among the providers | It has no mode without tracking, and its player refused the machine this was built on, so nothing could be checked |
| oEmbed discovery on any address | The server would fetch what an editor types, and trust the HTML it gets |
| `RUBREL_EMBED_PROVIDERS` in the environment | Only the operator could change it, and the admin could not show it |
| A player library (Plyr, Video.js) | 20 to 200 kB of script for what browsers do |
