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
  14) and about rasters over 1920 px a side, which an old console holds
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
- **Pages show images with `<img>` or a CSS background.** An SVG drawn
  that way runs no script and loads nothing from elsewhere in any browser.
  Each image response also carries a `Content-Security-Policy` of
  `default-src 'none'` with `sandbox`, for an SVG opened on its own. A
  picture with a height is a box with `background-size` (`contain`,
  `cover` or `fill`), which the oldest consoles have and `object-fit`
  isn't.
- **`inline: true` draws an SVG in the page**, so it takes the theme's and
  an alert's colors (`currentColor`, `var(--…)`). The loader rebuilds it
  from an allowlist of elements and attributes, with its own serializer:
  no script, event handler, `javascript:` or outside reference, link or
  file survives, so the page is safe in the browsers that predate 0024's
  policy as well. A value may name only the CSS functions a drawing needs
  (`var`, `calc`, colors, transforms, a closed `url(#…)` within the
  drawing), with no escape or comment to hide another in, so
  `image-set()` and the like can't fetch from elsewhere. References stay
  within the drawing; its ids and classes take a prefix of its own, and
  a class is kept only when its names are plain (letters, digits, `-`
  and `_`); its `<style>` rules are scoped to it (one with an @-rule, a
  rule left open, or a selector starting with `~` or `+`, which would
  reach its siblings, is left out). `check` warns about
  what it left out that a drawing might have meant, and about a drawing
  over 64 KB, which every load of its pages carries. Only an SVG from the
  `images` folder, of up to 256 KB, is drawn inline: one in Home
  Assistant's `www` folder could change unseen by `check`.
- **Pages load images only from the server** (`img-src 'self' data:
  blob:`, beside 0024's policy), so a drawing that slipped past the
  sanitizer still couldn't fetch from elsewhere. A `blob:` address is
  one the page made itself, for a camera frame (below).
- **`image_entity` shows an entity's picture**: an image entity's, a
  camera's latest frame or a person's photo. The page names it at
  `/<site>/_/picture/<entity>?v=<version>`, the version a hash of what
  could change it (the entity's state and `entity_picture`, and for a
  camera the 10-second step, on the clock, so every console's camera
  changes together); the stream sends a picture's slot a new address
  when it changes, and the page loads the new image before swapping it
  in, so the picture neither blanks nor collapses. The server fetches it
  when a console asks, through `ha.Files`, at the entity's
  `entity_picture`: for an image entity or a camera, its proxy with a
  token for that entity alone, so the server's own token is never sent
  for a file, and file requests don't follow redirects. A camera's frame
  is asked for at the size the picture shows it: the page names it
  without a size, and its script asks for the narrowest of 320, 640, 960
  and 1280 wide (16:9) that covers the picture's box, which Home
  Assistant scales a JPEG down to (no smaller). A console decodes no
  more than it shows, and consoles showing a camera at one size share a
  fetch; a camera picture needs the page's script, as a chart does. The
  frame is never stored by a browser (`no-store`): a console
  left on all day would otherwise write one to its disk cache every 10
  seconds and push out what is worth keeping. So that nothing asks for a
  frame twice, the page swaps in the very `<img>` that loaded it, and a
  picture with a height (a background) gets the frame fetched once into
  a `blob:` address, which loads again from memory.
  The server keeps the last copy (a camera's for each size), and asks
  Home Assistant again with its ETag only once the copy is 10 seconds
  old (5 for a camera), so
  consoles asking together cost one fetch. Only the entities a site's
  pictures name are served; a photo from outside Home Assistant isn't.
- **A picture's `tap_action` opens a page**, as a panel button's does:
  `navigate` or `none`, no service calls.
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
- An inline SVG loses what a page shouldn't run (scripts, animations,
  links), and an SVG using a feature outside the allowlist draws without
  it. An image keeps everything, in its own colors.
- Images take the server's memory: up to 4 MB each, once per site file
  that names them however many of its pictures show them, and the last
  copy of each entity's picture. Each reload of a site file reads its
  images again.
- A camera picture is a still, every 10 seconds, not a stream: an old
  console can't play one, and a stream would hold a connection to Home
  Assistant per console.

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
- **Entity pictures fetched by the browser from Home Assistant**, at its
  `entity_picture` address. Rejected: a console may not reach Home
  Assistant, and the address carries an access token that changes every
  few minutes.
- **Every SVG inline.** Rejected: it would always pass through the
  sanitizer, and lose what it leaves out, for colors most pictures don't
  need; and each page would carry every drawing.
- **One copy of each image for the whole server**, kept across sites
  and reloads by path and file stamp, read again only when the file
  changes. Not done: it saves memory and reading only on a server with
  several sites naming the same large images, which hasn't been needed.
  It fits in the loader (`internal/site/images.go`) without changing the
  site file or the pages, if the hardware calls for it.
- **Sanitizing by removing what's known to be dangerous.** Rejected: a
  denylist misses what it doesn't know; an allowlist leaves out only
  what a drawing rarely needs.
