# 0023 — The admin on a port of its own, always HTTPS; consoles' tokens swapped daily over plain HTTP

- **Status:** Accepted
- **Date:** 2026-12-10
- **Builds on:** [0014](0014-console-pairing-and-https.md),
  [0015](0015-server-routes-under-underscore.md)
- **Supersedes:** [0015](0015-server-routes-under-underscore.md)'s
  admin sign-in on the consoles' port, and
  [0014](0014-console-pairing-and-https.md)'s admin key and console
  tokens over plain HTTP, warned about but allowed

## Context

HTTPS is opt-in on the consoles' port, and many servers run without it.
Over plain HTTP, anyone who can watch the network reads what crosses it:

- **The admin key** as it is typed in, or the session cookie after it.
  With either they can pair a console of their own, and so press every
  button. Only encryption protects the admin.
- **A console's cookie.** Its token stays valid until the console is
  revoked, which may be years. A copy taken once works as long.

Refusing to sign in over plain HTTP leaves a server without HTTPS with no
way in, and judging "a browser on this machine" by address fails twice: in
a container the host's browser comes from the bridge network's gateway,
and a reverse proxy on the same machine comes from loopback for everyone
behind it. A proxy that serves HTTPS and passes requests on over plain
HTTP also hides the browser's address and its HTTPS from the server.

The app already keeps the admin apart: consoles on the console port, the
Core in Home Assistant's sidebar.

## Decision

- **Standalone with pairing, the admin has a port of its own that serves
  only HTTPS** (`ADMIN_PORT`, default 8443): the Core, sign-in and
  approving consoles. It serves `TLS_CERT`'s certificate, or else one the
  server makes on its first start and keeps beside the admin key, logging
  its SHA-256 fingerprint at each start. That one lasts 825 days, the
  longest iOS and macOS accept for a TLS server's certificate, and a start
  in its last 30 days makes a new one. There is no plain-HTTP sign-in,
  and no setting that makes one.
- **The consoles' port has no admin side** while consoles pair: sign-in
  and the Consoles tab answer 404 there. Without pairing it is everything,
  as before: turning pairing off already trusts the network.
- **The two ports keep apart.** `http://host:8080` and `https://host:8443`
  are different sites to the browser, so the cross-origin check refuses a
  console page's requests to the admin; the admin cookie is `Secure` and
  `SameSite=Strict`, never sent over plain HTTP; a console's cookie that
  reaches the admin port is ignored.
- **Trusted proxies are named, by address**, for the consoles' port.
  `TRUSTED_PROXIES` (the app's `trusted_proxies`) lists addresses or
  ranges. From those only, the server takes the browser's address from
  `X-Forwarded-For` (the last entry that isn't a trusted proxy) and HTTPS
  from `X-Forwarded-Proto` (its last value): the address pairing limits
  and logs, and cookies' `Secure`.
- **Over plain HTTP, a console's token is swapped daily.** When the
  server sets a console's cookie again (the first request of a day, or
  after a restart), it sends a new token. The old one keeps working until
  the new one is used, so a lost answer never locks a console out, then
  for 2 minutes more, for requests already on their way. After that it is
  refused, and its use is logged with the console's name. The console's
  id (`hash` in the store file) doesn't change. The cookie lasts 30 days
  over plain HTTP, renewed each day the console is used.

## Consequences

- The admin key and session are always encrypted, on every setup, with
  nothing to configure. A container publishes one more port.
- The server's own certificate makes browsers warn, once per browser or
  again from time to time. It stops listeners, not someone who intercepts
  the first visit with a certificate of their own: the logged fingerprint
  lets the admin compare once, and a real certificate removes both the
  warning and the doubt.
- A reverse proxy in front of the admin port connects to it over HTTPS,
  trusting the server's certificate or using the admin's own.
- A browser is no longer the admin and a paired console at once: the
  admin port has no device cookie of its own to follow.
- A console cookie copied off the network stops working within about a
  day. If the copy is used first after a swap, the console's own cookie is
  the one refused, and it shows a code: someone notices either way.
  Someone who keeps listening gets each new token too; only HTTPS on the
  consoles' port stops that.
- Swapped-out tokens are remembered in memory, for 30 days; after a restart
  a copied token is refused without being named in the log.
- A range in `TRUSTED_PROXIES` that holds other machines lets them claim
  any address and HTTPS. The docs say to name only the proxy.
- The app's ingress port stays plain HTTP: only the Supervisor's proxy
  reaches it, on Home Assistant's internal network.

## Alternatives considered

- **Refuse sign-in over plain HTTP, except from loopback, with a setting to
  allow it.** A same-machine proxy passes as loopback, a container can't
  sign in at all, and the quickest way in is the setting that sends the
  key in the clear. Rejected.
- **One port answering both plain HTTP and HTTPS**, told apart by a
  connection's first byte. It works, but a separate port matches the app,
  is simpler to explain, and keeps consoles away from the admin side.
  Rejected.
- **A challenge-response sign-in in the browser.** Web Crypto is only
  given to secure pages, and the session cookie after it would still be
  readable. Rejected.
- **A shorter console cookie alone.** The server would still take the
  token for as long as the console is paired. Rejected.
