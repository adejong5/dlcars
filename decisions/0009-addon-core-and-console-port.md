# 0009 — The add-on: the Core in the sidebar, consoles on an opt-in port

- **Status:** Accepted; the console port without a login is superseded by
  [0014](0014-console-pairing-and-https.md)
- **Date:** 2026-12-03
- **Driven by:** [0001](0001-old-hardware-is-a-primary-constraint.md), [0005](0005-server-side-ha-and-deployment.md), [0008](0008-site-file.md)

## Context

The add-on is the path for people who don't run their own containers. Three
things stand between installing it and a console on the wall:

- **Where the site file goes.** Add-on users can't mount files the way a
  container user can, and need to find and edit the file with the tools a
  Home Assistant install already has.
- **Seeing whether it worked.** A site file with a mistake doesn't load; the
  server log is buried in the add-on's Log tab.
- **Reaching a console.** Ingress pages run inside the Home Assistant
  frontend, behind its login. The old browsers this project exists for
  ([0001](0001-old-hardware-is-a-primary-constraint.md)) can run neither.

## Decision

- **The site file lives in the add-on's config folder.** The add-on maps
  `addon_config` read-write: `/addon_configs/<repository>_dlcars/` on the
  host, `/config` in the container, reachable from the Studio Code Server,
  Samba share and SSH add-ons. On first start the server writes a starter
  `site.yaml` there that loads and shows a real entity (`sun.sun`).
- **The Core is the page at `/`.** In the sidebar (ingress) it shows the
  site file's state: its path as the user sees it, the problems and entity
  warnings with their lines, each page with its address for consoles, and
  how to turn the console port on. It follows the file over SSE and refreshes
  when the site, its problems or its warnings change, so it can sit beside an
  editor. It asks the Supervisor (`hassio_api`, `/addons/self/info`) for the
  config folder's name and the console port. Standalone, the same page serves
  as the server's home page, and the component demo is at `/components`.
- **Consoles use a separate port that is off by default.** The add-on
  declares the server's port with no host port (`8080/tcp: null`). The user
  sets one under the add-on's Network settings to turn it on. Pages served
  there have no login.

## Consequences

- Turning on the console port lets anyone on the network open the pages and
  press their buttons. The Core, the add-on's documentation and the port's
  description all say so. The cross-origin and htmx-only checks on actions
  ([0006](0006-live-updates.md)) still stop other web pages from pressing
  them.
- The console port and ingress reach the same server, so the Core is also
  visible on the console port. It shows file paths and problems, nothing
  secret.
- The add-on image runs as root ([0005](0005-server-side-ha-and-deployment.md))
  so it can write the starter file and read its options.
- `hassio_api` gives the add-on read access to the Supervisor API with the
  default role.

## Alternatives considered

- **Console port on by default.** One step fewer, but an unauthenticated
  page appears on the network the moment the add-on is installed. Rejected:
  opting in is one field.
- **Authenticate consoles** (a token in the URL, or a login page). Old
  kiosk browsers handle neither reliably, and a token in a URL is visible on
  the console. Rejected: the trusted network is the boundary.
- **Edit the site file in the Core.** A web editor is a large surface
  (concurrent edits, validation as you type) that the Studio Code Server
  add-on already provides, with the schema. The Core shows state instead.
