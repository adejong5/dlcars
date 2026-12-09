# 0008 — Dashboards are a site file, not code

- **Status:** Accepted; one site per server superseded by
  [0020](0020-several-sites-and-console-places.md)
- **Date:** 2026-12-03
- **Driven by:** [0002](0002-server-side-rendering.md), [0005](0005-server-side-ha-and-deployment.md)

## Context

A dashboard is a layout of known components bound to Home Assistant entities:
which pages, which sections, which entity each readout shows and how. Who
writes that layout shapes everything around it:

- **App users** install a prebuilt image. They cannot compile anything, so
  any dashboard defined in code is out of their reach.
- **People working with an AI agent** iterate fastest against a strict format
  and a checker that names the line that's wrong, rather than code that fails
  to compile or silently drops a misspelled reference.
- **Personal data** (entity ids, room names, the layout of a home) must never
  enter this repository. Anything that has to live in the source tree to work
  is one mistake away from being committed.

## Decision

**A site's dashboards are one YAML file, read and checked at run time.**

- The server reads the file named by `SITE` (default `site/site.yaml`, which
  git ignores; the app uses `/config/site.yaml`). The format is documented
  in [the site file reference](../docs/site-file/README.md); [`examples/site.yaml`](../examples/site.yaml)
  uses all of it and is what the tests load.
- **Strictly checked.** Unknown settings, settings that don't apply to a
  section's kind, references to undefined controls or presets, bad colors
  and the like are all errors, reported together as `file:line: message` with
  a suggestion for a misspelled name.
- **Reloaded live.** The server checks the file every two seconds. A change
  that loads replaces the whole site at once and refreshes open pages
  ([0006](0006-live-updates.md)); one that doesn't is logged and shown in
  `/healthz`, and the last good site keeps serving. Polling, not filesystem
  events, so it works on network shares and bind mounts.
- **Presets instead of functions.** Formatting and thresholds are settings
  (`decimals`, `states`, `alert_at`, …), bundled into named presets: built-in
  ones in Duotronic LCARS, and a site's own under `presets:`.
- **Plain YAML.** One file, parsed with `go.yaml.in/yaml/v3`. Home
  Assistant's `!include` is not supported, and is rejected with a clear
  message.

## Consequences

- Building a site needs no Go toolchain and no rebuild: an app user drops
  a file in place, and an agent edits, checks and sees the result in seconds.
- A site can only use what Duotronic LCARS provides. A new kind of console or
  behavior is a change to Duotronic LCARS, made in Go and then available to every
  site's file. Site files stay pure data.
- No personal data is needed to build or test Duotronic LCARS; the repository
  carries only the example site.
- One dependency (the YAML parser) joins the WebSocket client.

## Alternatives considered

- **Site defined in Go, in a gitignored file in the source tree.** Unlimited
  flexibility, but every change is a rebuild, app users cannot use it at
  all, and personal data sits inside the repository, protected only by
  `.gitignore`.
- **Site in Go, in a separate private module importing Duotronic LCARS.** Keeps
  personal data out of the tree, but makes Duotronic LCARS's internals a public API
  and still excludes app users.
- **JSON.** No dependency, but unpleasant to write by hand and unfamiliar to
  Home Assistant users, who already write YAML.
- **`gopkg.in/yaml.v3`.** The same library under its old path, archived and
  unmaintained since 2025; `go.yaml.in/yaml/v3` is its maintained
  continuation. `go.yaml.in/yaml/v4` was too new to build the site format on.
