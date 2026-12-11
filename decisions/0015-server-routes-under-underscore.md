# 0015 — The Core in tabs, the server's routes under `/_/`, and an admin sign-in

- **Status:** Accepted; pages at `/<slug>` superseded by
  [0020](0020-several-sites-and-console-places.md); sign-in on the
  consoles' port by [0023](0023-admin-port-always-https.md)
- **Date:** 2026-12-06
- **Builds on:** [0008](0008-site-file.md), [0009](0009-addon-core-and-console-port.md),
  [0014](0014-console-pairing-and-https.md)
- **Supersedes:** [0014](0014-console-pairing-and-https.md)'s HTTP Basic
  login for the standalone admin page

## Context

The Core had grown into one long page (the site file, the pages, the
consoles) plus a separate Consoles page and the component demo, and a
paired console opening `/` saw the admin's Core.

The server's routes (`/static`, `/sse`, `/cells`, `/action`, `/components`,
`/consoles` and others) shared the namespace of the site's pages, so each
new one took a page name away from the site file.

Standalone, the admin page used HTTP Basic. The browser resends the password
only to paths it guesses are in the same protection space, and nothing on
the screen shows whether you're signed in, so whether `/` was the admin's
Core or a console's page depended on browser behavior.

## Decision

- **The Core is four tabs.** **LCARS** (`/`), the site file's state, is
  the top-left panel of every page, dashboards included; down the left
  column are **Consoles**, setting up and pairing consoles, with
  the certificate's name and expiry; **Pages**, each page with its address
  for consoles; **Components**, the demo. With HTTPS on, the addresses use
  the certificate's name.
- **A console's `/` is its status** (Home Assistant's connection, the site,
  its name), with no Consoles tab. On the app's consoles' port, this
  holds without pairing too: the admin side is the sidebar.
- **Every route but `/` and `/healthz` is under `/_/`.** A slug can't start
  with `_`, so the server's routes never take a page's name; `healthz` is
  the only reserved slug, kept where health checks expect it.
- **Standalone, the admin signs in** at `/_/login` with `ADMIN_KEY`. The
  session is a cookie (`HttpOnly`, `SameSite=Strict`, `Secure` over HTTPS)
  holding its expiry and an HMAC of it keyed by `ADMIN_KEY`, for 30 days:
  the server keeps no sessions, and changing `ADMIN_KEY` signs everyone out.
  A failed sign-in waits a second.

## Consequences

- `/components` and `/consoles` moved to `/_/components` and
  `/_/consoles`.
- Signing out is a button on the Consoles tab. A session can't be ended
  from elsewhere except by changing `ADMIN_KEY`.
- The admin's browser is signed in, not paired: it sees the pages as the
  admin, and isn't listed among the consoles.

## Alternatives considered

- **Keep the routes and reserve their names.** Each new tab takes a name
  from the site file. Rejected.
- **Tabs as `/?tab=pages`.** No new routes for the tabs, but the actions
  still need routes, and the addresses read worse. Rejected.
- **Site pages win a clash.** The Core would silently lose a tab.
  Rejected.
- **Keep HTTP Basic.** No server state either, but no sign-out and no sign
  of being signed in. Rejected.
