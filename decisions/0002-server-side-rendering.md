# 0002 — Render dashboards on the server

- **Status:** Accepted
- **Date:** 2026-12-03
- **Driven by:** [0001](0001-old-hardware-is-a-primary-constraint.md)

## Context

The hard browser floor is the client JavaScript toolchain (ES-module entry
point, es2020 bundle targets, `Proxy`-based framework runtimes). No amount of
CSS work lowers it. To serve browsers below ~2020 the framework runtime and
ESM-only delivery have to stay **off the client**.

## Decision

Render the dashboards **on the server**. A backend holds the Home Assistant
connection, renders the LCARS HTML from current entity state, and the browser
receives plain HTML. This eliminates all three hard floors at once: there is no
ES-module entry point, no es2020 bundle, and no `Proxy`-based client runtime to
require.

## Consequences

- **Requires a backend** (an operational component; see
  [0004](0004-server-stack-go.md) and
  [0005](0005-server-side-ha-and-deployment.md)).
- Home Assistant is talked to **server-side**, so the long-lived token lives in
  the server environment and never reaches the browser — no static build ever
  carries a secret.
- There is no client-side fine-grained reactivity; updates are server-rendered
  fragments. Acceptable for a status dashboard.
- CSS features still gate **visual fidelity** (they don't stop the page
  loading); that is handled separately by writing every stylesheet against an
  old-browser baseline ([0007](0007-compat-css-is-the-source.md)).

## Alternatives considered

- **A client-rendered SPA with a legacy build + polyfills.** Rejected:
  `Proxy`-based framework runtimes can't be polyfilled, so the floor stays
  ~2017 at best, for a lot of build complexity and little reach.
- **Pure no-JS server rendering with `<meta refresh>`.** Considered and kept as
  the conceptual ultimate-compatibility fallback, but rejected as the primary
  approach because of full-region reload flicker and loss of partial updates.
  See [0003](0003-htmx-for-partial-updates.md).
