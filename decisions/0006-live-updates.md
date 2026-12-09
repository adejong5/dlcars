# 0006 — Live updates: SSE primary, infrequent polling fallback

- **Status:** Accepted
- **Date:** 2026-12-03
- **Driven by:** [0003](0003-htmx-for-partial-updates.md)

## Context

The dashboard needs live data and controls without full-page refreshes. With
htmx chosen, the transport options are: periodic **polling**, **Server-Sent
Events (SSE)**, or **WebSocket**.

## Decision

**SSE is the primary update path; an infrequent poll is the fallback.**

- The server holds the one HA WebSocket and broadcasts entity changes
  internally (the store's subscribe mechanism). A `GET /sse` endpoint streams
  per-element HTML fragments; the htmx **sse extension** swaps each into the
  element whose `sse-swap` matches the event name.
- **A site change reloads open pages.** When the site file changes
  ([0008](0008-site-file.md)), the stream sends a `reload` event; the frame's
  `sse:reload` hook fetches `reload`, whose `HX-Refresh` header makes htmx
  reload the page, since its elements may have changed.
- **Events are keyed by page element, not entity.** Each rendered element's
  id (`{slug}-{n}`) is its HTML id, its SSE event name, and its poll path, so
  one entity can appear on several pages with different presentations.
- Each live cell **also** has `hx-get="cells/{id}" hx-trigger="every 60s"` — an
  **infrequent fallback poll** that reconciles anything SSE missed (a dropped
  connection, a dropped notification under load, or a client without SSE). The
  same fragment renderer serves both paths.
- **Controls** are `hx-post` forms that call the HA service and return the
  updated fragment. The server accepts only htmx requests (`HX-Request:
  true`) and same-origin requests, so another site cannot trigger a control
  (CSRF); controls therefore need JavaScript.

Because SSE delivers promptly, the poll is a safety net, not the mechanism — so
its interval is deliberately long (60s) to keep traffic negligible.

## Consequences

- Prompt updates with little traffic; the slow poll guarantees eventual
  consistency without hammering the server.
- The SSE endpoint must clear the server's `WriteTimeout` per-connection
  (`http.ResponseController`) and emit periodic keepalive comments so proxies
  don't close the idle stream.
- `EventSource` is ~2011+, comfortably within the support floor; the fallback
  poll covers anything older or any dropped stream.

## Alternatives considered

- **Polling only.** Simpler, maximal compatibility, but either chatty (short
  interval) or laggy (long interval). SSE gives promptness while the long poll
  keeps the compatibility safety net.
- **WebSocket to the browser.** Lowest-latency but heaviest, reintroduces a
  browser-side socket, and is unnecessary for periodic telemetry. Held in
  reserve.
