# 0025 — Pictures show image files the server holds, served by content

- **Status:** Accepted
- **Date:** 2026-12-11
- **Builds on:** [0001](0001-old-hardware-is-a-primary-constraint.md),
  [0008](0008-site-file.md), [0019](0019-settings-follow-ha-ha-lcars-and-lcards.md),
  [0024](0024-scripts-only-from-files.md)

## Context

A dashboard often wants a picture: a deck plan, a floor plan, a logo, a
schematic. Home Assistant's picture card takes an `image` address, usually
`/local/…` (its `www` folder) or any URL, and the browser fetches it. A
console can't be trusted to do that: it may not reach Home Assistant or the
internet, an `http:` image on an HTTPS console is blocked, and an image the
server never sees can't be checked or kept small for old hardware.

## Decision

- **A `picture` section shows an image file the server holds**: one from
  the `images` folder beside the site files, named relative to it
  (`image: deck-plan.svg`), or one from Home Assistant's `www` folder,
  named as Home Assistant's dashboards name it (`image: /local/deck.svg`).
  The settings are Home Assistant's picture card's where it has them
  (`type: picture`, `image`, `alt_text`), as 0019 asks, so a picture card
  showing a `/local/` file pastes in as it is. Any other address, a URL
  above all, is an error.
- **Image files load with their site.** The loader reads each named file
  through an `os.Root` on the folder, so no name (`..`, an absolute path, a
  link out of the folder) reads anything outside it, and checks it: SVG,
  PNG, JPEG, GIF or WebP, its content the type its extension says, up to
  4 MB. A missing or bad file is an error like any other, and the site's
  last good version keeps serving. `check` warns about WebP (Safari before
  14) and about rasters over 2560 px a side, which an old console holds
  whole in memory.
- **The watcher follows the files.** It stats every image file a site file
  named, found or not, each time it checks the site file, and loads the
  site again when one changes or arrives.
- **The server fetches `/local/` images from Home Assistant** when a site
  that names one loads, as it passes on LCARdS's alert sounds, and asks
  again every minute with the copy's ETag, so an unchanged file costs a
  304. The same checks apply. A new or changed file reloads the pages that
  show it; one Home Assistant doesn't serve, or that fails the checks, is a
  warning on the site (and in `check`, which fetches each once), and the
  last good copy, if any, keeps showing.
- **Each image is served at `/<site>/_/image/<hash>.<ext>`**, named by its
  content's hash, from memory, under the site, so pairing guards it as it
  does the pages. A browser keeps it for a year: a changed file is a new
  address on the page drawn again. SVG is gzipped like the pages.
- **Pages show images with `<img>` or a CSS background**, never inline.
  An SVG drawn that way runs no script and loads nothing from elsewhere in
  any browser, so no sanitizer is needed. Each image response also carries
  a `Content-Security-Policy` of `default-src 'none'` with `sandbox`, for
  an SVG opened on its own. A picture with a height is a box with
  `background-size` (`contain`, `cover` or `fill`), which the oldest
  consoles have and `object-fit` isn't.
- **The frames are the stylesheets'.** `frame: picture` is the image frame,
  the heading its title; `frame: bracket` is a bracket on each side. Their
  colors are theme slots, so a theme and an alert mode recolor them.

## Consequences

- A dashboard's pictures work on a console that reaches only the server,
  and `check` catches a missing, mistyped or oversized file before a
  console does.
- A `/local/` image's problems are warnings, not errors: the site file
  loads before Home Assistant answers, and Home Assistant may be down. Its
  picture is empty until the file arrives.
- The server holds a background fetcher, started by the first site that
  names a `/local/` image.
- An SVG can't take the theme's colors (`currentColor`, `var(--lcars-…)`):
  that needs it inline in the page, and so a sanitizer for the browsers
  that predate 0024's policy.
- Images take the server's memory: up to 4 MB each, once per file however
  many pictures show it.

## Alternatives considered

- **Serve the files from disk on each request.** Less memory, but the
  page and the file could disagree between a change and the reload, and
  every request would touch the disk. Rejected: sites are small, and a
  site's images change with it.
- **Any URL, fetched by the browser.** Rejected: a console may not reach
  it, and nothing could be checked.
- **`/local/` fetched when a console asks for it**, behind a short cache.
  Rejected: an open page's `<img>` never asks again, so a changed file
  wouldn't show until the page reloaded for another reason, and the page
  couldn't name the image for its content.
- **SVG inline in the page.** Rejected for now: it needs a sanitizer.
