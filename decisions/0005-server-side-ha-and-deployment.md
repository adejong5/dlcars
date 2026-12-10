# 0005 — Server-side HA connection; one binary for container and app

- **Status:** Accepted
- **Date:** 2026-12-03
- **Driven by:** [0002](0002-server-side-rendering.md), [0004](0004-server-stack-go.md)

## Context

With server-side rendering, the server, not the browser, holds the Home
Assistant connection and credentials. Two things to settle: how the server
talks to HA, and how it is deployed.

## Decision

**Connection.** The server runs a Go **HA client** — WebSocket subscription to
`state_changed` for live state, and `call_service` over the same WebSocket,
correlated with HA's result reply — caching the latest entity states for
rendering. The **long-lived token lives only in the server environment**; it
never reaches the browser. A **mock mode** (fabricated, drifting entities)
supports offline layout work and the test suite.

**Deployment.** One binary runs both as a **standalone Docker container** and
as a **Home Assistant app**, serving identical content:

- **Ingress** for the app's own page, for HA's authenticated proxy and
  the in-sidebar panel. (Consoles reach the app on a separate, opt-in
  port: [0009](0009-addon-core-and-console-port.md).) HA serves the app
  under a per-request path prefix
  (`X-Ingress-Path`); the server reads that header, on the sidebar's port
  only and only in the proxy's `/api/hassio_ingress/<token>` form, and renders
  `<base href="{prefix}/">` with **relative URLs throughout**, so the same
  markup works at `/` (standalone) or under the prefix (app).
- **Supervisor-aware connection.** When `ADDON` is set (auto-detected from
  `SUPERVISOR_TOKEN`), the client uses `ws://supervisor/core/websocket` with
  `SUPERVISOR_TOKEN` instead of `HA_HOST`/`HA_TOKEN`, so the app needs no
  configuration. Standalone runs default to mock mode; the app defaults to
  live data.
- **Multi-arch static binary.** The Dockerfile cross-compiles a CGO-free
  binary via buildx `TARGETOS`/`TARGETARCH`/`TARGETVARIANT` into a `scratch`
  image. Its two targets differ only in the user: the default (standalone)
  runs unprivileged and is published as one multi-arch image (amd64, arm64,
  arm/v7, arm/v6); `addon` runs as root, as apps conventionally do, to
  read the Supervisor's options and write into its config folder.
- **Env-driven config.** Every setting is an environment variable. In the
  app, the options on its Configuration tab (`/data/options.json`) fill in
  whatever the environment leaves unset.
- **App repository.** `addon/config.yaml` plus the root `repository.json`
  make this repository an app repository. The Supervisor pulls prebuilt
  per-arch images (`ghcr.io/adejong5/{arch}-dlcars`) that the release
  workflow publishes on a `v*` tag, so the app folder needs no Dockerfile,
  `build.yaml`, or `run.sh`.

## Consequences

- No token in any client bundle — there is no client bundle.
- The standalone container fits any Docker host on the LAN and works with any
  HA install type; the app path additionally requires HA OS or Supervised.
- Relative URLs are mandatory everywhere — an absolute path breaks the app.
- `addon/config.yaml`'s `version` must track the published image tag.

## Alternatives considered

- **App only.** Simplest auth story, but excludes HA Container/Core installs
  and makes local development depend on a Supervisor. Rejected in favor of
  one binary that serves both.
- **Client-side HA WebSocket.** Rejected: it leaks the token into the browser
  and requires a modern browser — the opposite of the project goal.
