# 0020 — Several sites on one server; each console belongs to one and has a place in it

- **Status:** Accepted
- **Date:** 2026-12-09
- **Builds on:** [0008](0008-site-file.md), [0009](0009-addon-core-and-console-port.md),
  [0014](0014-console-pairing-and-https.md), [0015](0015-server-routes-under-underscore.md),
  [0016](0016-fixed-size-dashboards.md)
- **Supersedes:** [0008](0008-site-file.md)'s one site file per server, and
  [0015](0015-server-routes-under-underscore.md)'s pages at `/<slug>`

## Context

A server served one site file, of at most seven pages. A household with a
bridge display, a kitchen tablet and a bedside clock wants a site for each:
different pages, panels and screen sizes. Outside the app that meant one
server per site, each with its own port and its own paired consoles. The app
can't do even that: Home Assistant installs an app once, and the app reads
one `site.yaml`.

Each console also showed whatever page its browser was last pointed at. A
kiosk that restarts goes back to the address it was set up with, and moving
a console to another page meant walking to it.

## Decision

- **`SITE` names a folder of site files, or one file.** Each `*.yaml` file
  in the folder is a site, named after its file: `sites/bridge.yaml` is the
  site `bridge`. A name is lower-case letters, digits and `-`, as a page's
  slug is; a file with any other name isn't loaded, and the Core says why.
  The default is `site/` standalone and `/config/sites` in the app. One
  file still works, as one site named after it.
- **Each file loads and reloads on its own.** A mistake in one leaves the
  others serving, and the site with the mistake keeps its last good version,
  as a single site always did. Files added or removed add or remove sites
  without a restart.
- **A site's pages are at `/<site>/<page>`.** Everything a site's page asks
  for is under `/<site>/_/`, so its relative addresses (the live stream,
  polls, buttons, sliders, charts, stylesheets) need only the page's base
  to be `/<site>/`. The server's own pages stay under `/_/`
  ([0015](0015-server-routes-under-underscore.md)), which no site can name.
- **A paired console belongs to one site.** The admin chooses it when
  approving the console's code (with one site there is nothing to choose).
  The console can open only that site's pages: another site's page sends it
  back to its own, and another site's parts answer 404.
- **The server remembers each console's page.** A paired console that
  opens a page is recorded there, in the paired-consoles file. `/` sends it
  to that page, or its site's first if the page is gone, so a kiosk is set
  up with the server's address alone and comes back to where it was. Its
  LCARS tab, its status, moves to `/_/status`.
- **The admin can move a console.** The Consoles page shows the page each
  console is on and offers every site's pages; choosing one records it and
  tells the console's open pages, over their live stream, to go there.
  Choosing another site's page moves the console to that site.
- **A console the admin signed in on is both.** The admin opens every
  site; when the same browser is a paired console, the page it opens, of
  any site, is its place, and its pages follow a move like any console's.
- **The app moves its one site file into the folder.** On start, if
  `/config/sites` has no site files and `/config/site.yaml` exists, the app
  moves it to `/config/sites/home.yaml`; otherwise it writes the starter
  there.

## Consequences

- One app, or one server, serves every console in a house, each with its
  own site, and each console is pointed at the server's address alone.
- Every page address gains its site: `/ops` becomes `/<site>/ops`. Consoles
  set up with the old addresses must be pointed at the new ones, or at `/`
  once paired.
- Consoles paired before this have no site. With one site they take it the
  first time they open a page; with several, they wait on their status page
  until the admin picks a page for them.
- Without pairing there are no consoles to tell apart: any browser opens
  any site's pages, and nothing is remembered. Moving consoles needs
  pairing.
- Sites share the server's settings: one theme, one Home Assistant
  connection, one set of paired consoles.
- Recording a console's page writes the paired-consoles file each time the
  console changes page, which is rare on a wall console.

## Alternatives considered

- **Addresses stay `/<page>`, and the console's cookie picks the site.**
  Shorter addresses, and two sites could each have `/ops`. But without
  pairing, and in the Core, a site would need another way to be named, so
  addresses would mean different things to different browsers. Rejected:
  an address names one page for everyone.
- **One site file with a list of sites.** One file to edit, and presets
  and controls shared between sites. But one mistake would stop every site
  from reloading, and the file would grow long. Rejected: a file per site.
- **Only the console moves itself.** Simpler, but someone has to walk to
  each kiosk to change what it shows. Rejected: moving consoles from the
  Consoles page is most of the point of giving them places.
