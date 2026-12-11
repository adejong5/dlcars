# 0014 — Consoles pair with a code; the console port serves HTTPS

- **Status:** Accepted; the standalone admin's HTTP Basic login superseded
  by [0015](0015-server-routes-under-underscore.md); the admin key over
  plain HTTP and its 12-hour session there, and console tokens over plain
  HTTP, by [0023](0023-admin-port-always-https.md)
- **Date:** 2026-12-06
- **Builds on:** [0005](0005-server-side-ha-and-deployment.md),
  [0006](0006-live-updates.md), [0009](0009-addon-core-and-console-port.md)
- **Supersedes:** [0009](0009-addon-core-and-console-port.md)'s console
  port without a login

## Context

Consoles reach Duotronic LCARS on the app's console port (or a standalone
server's port), which [0009](0009-addon-core-and-console-port.md) left
without a login: old kiosk browsers can run neither Home Assistant's login
nor a script-heavy one of Duotronic LCARS's, and a token in the address is visible
on the console. So anyone who reaches the port reads every page and presses
every button, with the app's nearly admin access to Home Assistant
behind them.

What old browsers do keep reliably is a cookie. A console is set up once,
by someone standing at it, and then runs for years.

## Decision

- **Consoles pair once.** A browser without a device cookie sees only a page
  with a four-character code, which reloads itself every few seconds. Someone
  with the admin page enters the code and a name for the console; its next
  reload collects a new 256-bit token in a cookie (`HttpOnly`,
  `SameSite=Strict`, `Secure` over HTTPS) and opens the page it asked for.
  The server keeps only the token's SHA-256 hash and the name, in a file
  (`internal/devices`).
- **Every request is checked**: pages, the polls, the SSE stream and
  actions. Only stylesheets, fonts and a bare health check are served
  without the cookie. Revoking a console deletes its hash and ends its open
  stream; its next request shows a new code.
- **The admin page is behind someone else's login.** In the app it is in
  the sidebar: the ingress port is a listener of its own that answers only
  the Supervisor's ingress proxy (`172.30.32.2`), so Home Assistant's login
  guards it. Standalone, it is on the server's port behind HTTP Basic with
  `ADMIN_KEY`, which every browser has built in.
- **Pairing is on by default, everywhere.** An open server would hand the
  house's controls to anyone who reaches its port, so that takes
  `PAIRING=false` (or the app's option off). Standalone, approving needs
  an admin key: `ADMIN_KEY`, or, without one, a key the server makes on
  its first start, keeps beside the paired consoles (`admin-key` in
  `DEVICES`'s folder, readable only by the server's user) and logs once.
  A server that can't save it doesn't start. Verbose logging and the debug
  API (`DEV`, `DEBUG_API`) are off unless set.
- **The console port serves HTTPS** when given a certificate: in the app,
  the `ssl` option reads it from Home Assistant's `/ssl` folder, where the
  Let's Encrypt app writes it; standalone, `TLS_CERT` and `TLS_KEY`. The
  files are read again when they change, so renewals need no restart.
- **Other sites can't use a console's cookie.** Besides `SameSite=Strict`,
  the cross-origin check refuses other sites' POSTs, actions also need the
  htmx header ([0006](0006-live-updates.md)), and the SSE stream refuses a
  request whose `Origin` or `Sec-Fetch-Site` names another site.
- **A narrower Home Assistant credential is possible**: the app's
  `ha_token` option takes a non-admin user's long-lived token, used
  directly instead of the Supervisor's.

## Consequences

- A console shows nothing to a browser it hasn't approved. Approving one
  needs the admin page and the code shown on the console, so someone at the
  console and someone with the admin page.
- Consoles already in use show a code once after the update.
- Without HTTPS the cookies, and standalone the admin key as it is typed
  in, cross the network in the clear; the Core, the Consoles page, the
  sign-in page and the log say so. Over plain HTTP an admin session lasts
  until the browser closes, at most 12 hours, rather than 30 days.
- A console whose browser clears cookies, or caps their lifetime (Chrome:
  400 days) without using the page, has to pair again. The server sets the
  cookie again each day a console is used, to keep it.
- Old devices may not trust the certificate's root: Let's Encrypt chains to
  ISRG Root X1, which Android before 7.1.1 doesn't have. Those need the
  root installed, or a certificate from a CA they trust.
- The buttons a console can press are only those of the site file's
  controls: the server holds the Home Assistant credential, and the browser
  never sees it.

## Alternatives considered

- **A token in the console's address.** Visible on the screen and in the
  browser's history. Rejected.
- **A login page.** A password to type on every console, often with no
  keyboard. Rejected: the code is entered on the admin page instead.
- **Client certificates.** The strongest, but installing one on each old
  device is the hard part. Rejected.
- **Allowing addresses** (IP allowlists). The network hands out addresses,
  and anyone can take one. Rejected as the boundary; a firewall can add it.
