# 0004 — Server stack: Go (net/http + html/template)

- **Status:** Accepted
- **Date:** 2026-12-03
- **Driven by:** [0002](0002-server-side-rendering.md)

## Context

The server ([0002](0002-server-side-rendering.md)) needs a language and
template engine. Candidates: Python (FastAPI + Jinja2), Go (net/http +
html/template), Node (Express/Fastify + a template engine).

Two goals weigh most:

- **Ship as a Home Assistant add-on as well as a plain container.** An add-on
  is a Docker image the Supervisor runs, and it must ship for
  aarch64/armv7/amd64. Footprint and multi-arch builds are therefore
  first-class: the same artifact should run lean on any host, regardless of
  where HA lives.
- **Minimalism.** The project's thesis is that a small, simple stack reaches
  further — the same reason htmx was chosen for the client
  ([0003](0003-htmx-for-partial-updates.md)).

Python's usual advantage for HA work is its client libraries. But inside an
add-on, HA is reached over plain WebSocket via the Supervisor proxy, and the
surface needed (subscribe to state changes, call services) is small — a thin
client in any language suffices.

## Decision

**Go, with the standard library: `net/http` for serving and `html/template`
for rendering.** The server holds the HA WebSocket connection, caches entity
state, renders LCARS fragments from `html/template`, and ships as one portable
static binary — wrapped unchanged as either a standalone container or an HA
add-on ([0005](0005-server-side-ha-and-deployment.md)).

## Consequences

- One small static binary, trivially cross-compiled for every add-on arch
  (`FROM scratch`, ~10–20 MB image, ~10 MB RAM); minimal attack surface and
  fast Supervisor installs and updates.
- `html/template` reproduces the LCARS class contract; each component is a
  named template block emitting the theme's exact markup.
- The HA WebSocket client is hand-written Go — more glue than Python's
  libraries, but modest for this scope.

## Alternatives considered

- **Python (FastAPI + Jinja2).** Best HA ecosystem, and Jinja2 maps cleanly
  to the markup. Rejected: larger images, slow armv7 builds (native wheels),
  and its HA-library advantage disappears behind the Supervisor proxy.
- **Node (Express/Fastify + templates).** Brings in the JavaScript toolchain
  the client side deliberately avoids, and is heavier than Go. Rejected.
