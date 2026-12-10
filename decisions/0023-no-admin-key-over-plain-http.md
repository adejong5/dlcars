# 0023 — No admin key over plain HTTP; trusted proxies; consoles' tokens swapped daily

- **Status:** Accepted
- **Date:** 2026-12-10
- **Builds on:** [0014](0014-console-pairing-and-https.md),
  [0015](0015-server-routes-under-underscore.md)
- **Supersedes:** [0014](0014-console-pairing-and-https.md)'s admin key
  and console tokens over plain HTTP, warned about but allowed

## Context

HTTPS is opt-in on every setup, and many servers run without it. Over plain
HTTP, anyone who can watch the network reads what crosses it:

- **The admin key** as it is typed in. With it they can pair a console of
  their own, and so press every button, for as long as it stays the key.
  A shorter session doesn't help: the key itself is out.
- **A console's cookie.** Its token stays valid until the console is
  revoked, which may be years. A copy taken once works as long.

The server can't tell a browser on the same machine from one across the
network by its address in a container: Docker's bridge network shows the
host's own browser as the gateway. And a reverse proxy that serves HTTPS
reaches the server over plain HTTP, from its own address, so without being
told about it the server can't tell its requests from a listener's.

## Decision

- **The admin key is typed in only where it can't be read.** Sign-in is
  allowed over HTTPS, through a trusted proxy that says the browser used
  HTTPS, or from loopback. Over plain HTTP from anywhere else the
  sign-in page explains and shows no form, a posted key isn't checked,
  and a session cookie from before isn't honored. `ALLOW_PLAIN_ADMIN=true`
  allows it anyway, for a network no one else uses; the page and the log
  say what that costs.
- **Trusted proxies are named, by address.** `TRUSTED_PROXIES` (the app's
  `trusted_proxies`) lists addresses or ranges. From those only, the
  server takes the browser's address from `X-Forwarded-For` (the last
  entry that isn't a trusted proxy) and HTTPS from `X-Forwarded-Proto`
  (its last value). That address is the one pairing limits and logs; the
  HTTPS sets cookies' `Secure` and allows sign-in.
- **Over plain HTTP, a console's token is swapped daily.** When the
  server sets a console's cookie again (the first request of a day, or
  after a restart), it sends a new token. The old one keeps working until
  the new one is used, so a lost answer never locks a console out, then
  for 2 minutes more, for requests already on their way. After that it is
  refused, and its use is logged with the console's name. The console's
  id (`hash` in the store file) doesn't change. The cookie lasts 30 days
  over plain HTTP, renewed each day the console is used.

## Consequences

- A container without HTTPS can't be signed in to until its owner chooses
  HTTPS, a proxy, or `ALLOW_PLAIN_ADMIN`: one more step at setup, taken on
  purpose. Running from source, `localhost` works as before.
- A console cookie copied off the network stops working within about a
  day. If the copy is used first after a swap, the console's own cookie is
  the one refused, and it shows a code: someone notices either way.
  Someone who keeps listening gets each new token too; only HTTPS stops
  that.
- Swapped-out tokens are remembered in memory, for 30 days; after a restart
  a copied token is refused without being named in the log.
- A range in `TRUSTED_PROXIES` that holds other machines lets them claim
  any address and HTTPS. The docs say to name only the proxy.
- Over HTTPS nothing changes: one token, a long-lived cookie.

## Alternatives considered

- **Allow plain sign-in from private addresses.** The listener is on the
  private network too. Rejected.
- **A confirmation step before a plain-HTTP sign-in.** Friendlier, but the
  key still crosses the network readable. Rejected as the default; it is
  what `ALLOW_PLAIN_ADMIN` amounts to.
- **A challenge-response sign-in in the browser.** Web Crypto is only
  given to secure pages, and the session cookie after it would still be
  readable. Rejected.
- **A shorter console cookie alone.** The server would still take the
  token for as long as the console is paired. Rejected.
- **A self-signed certificate made by the server.** Every console would
  have to accept it by hand, and old ones often can't. Left out.
