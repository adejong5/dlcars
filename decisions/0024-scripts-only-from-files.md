# 0024 — Pages run scripts only from the server's own files

- **Status:** Accepted
- **Date:** 2026-12-11
- **Builds on:** [0001](0001-old-hardware-is-a-primary-constraint.md),
  [0003](0003-htmx-for-partial-updates.md)

## Context

Some HTML in the pages isn't written by the server's templates: charts'
SVG from the chart engine, sliders' HTML from LCARdS's code, both with
entity names and states from Home Assistant in them. htmx already runs no
code from attributes or swapped-in content (`allowEval` and
`allowScriptTags` off), but an inline event handler (`onerror=`) or a
`javascript:` URL that slipped into a page would still run.

A Content-Security-Policy `script-src` stops that, but only if the pages'
own scripts pass it. They were 3 inline scripts in `frame.html`. Nonces
would let them stay inline, at the cost of a value per response and a
`'unsafe-inline'` fallback for browsers that predate them.

## Decision

- **The pages' own script is a file**, `static/page.js`: the alert sound,
  sizing charts and sliders to their boxes, and scaling a dashboard to the
  window. The screen size it scales from is in `data-screen-w` and
  `data-screen-h` on `<html>`. It loads deferred, after htmx, so its
  listeners are in place before htmx's first request.
- **Every response says `script-src 'self'`**, with the rest of the
  policy (`base-uri 'self'; object-src 'none'`, and `img-src 'self'
  data: blob:` from [0025](0025-pictures-from-the-site-folder.md)), on every
  port. No nonce,
  no hash and no `'unsafe-inline'`.
- **Templates hold no inline script, event handler or `javascript:` URL**;
  a test fails on one.
- Styles stay inline (`style=` throughout); `style-src` isn't limited.

## Consequences

- An injected inline handler or `javascript:` URL in a page doesn't run
  in a browser that knows CSP (Chrome 25, Safari 7 and later); older ones
  ignore the header and run the pages as before.
- A new script goes in `static/`, not in a template.
- htmx's `eval` features stay off: turning `allowEval` back on would also
  need `'unsafe-eval'`.

## Alternatives considered

- **Nonces on inline scripts.** A value per response, the fallback for old
  browsers, and the scripts stay where an edit can add data to them.
  Rejected: nothing in them needed to be inline.
- **A report-only phase first.** Every page and drawn chart and slider was
  checked for inline scripts and handlers, and none had any. Not needed.
