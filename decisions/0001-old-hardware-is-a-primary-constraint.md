# 0001 — Old-hardware browser support is a primary constraint

- **Status:** Accepted
- **Date:** 2026-12-03

## Context

The project exists to drive **old hardware** — wall-mounted tablets, smart
displays, and Raspberry Pis whose browsers can't run the modern Home Assistant
frontend. The aspiration is to support browsers **as old as ~2015**.

A modern client-side web stack cannot meet that. The hard floor is the
**JavaScript toolchain, not the CSS**:

- a module-based entry point (`<script type="module">`) requires native ES
  modules (~2017),
- current bundlers target `es2020` by default (~2020),
- modern reactive frameworks build on `Proxy`, which cannot be polyfilled,
- legacy (`nomodule`) bundles are an afterthought, when available at all.

So the realistic floor for a typical framework-based single-page app is
**~2020 (Chrome 87 / Safari 14)** — roughly five years above the goal. A
literal-2015 browser can't load such an app at all.

## Decision

Treat **~2015-era browser support as a first-class, architecture-driving
constraint**, not an afterthought. Concretely:

- The browser runtime must not depend on ES modules, a modern bundle target,
  or unpolyfillable language features; this rules out a client-rendered SPA
  (see [0002](0002-server-side-rendering.md)).
- Visual-fidelity features (CSS) must remain **flatten-able / fall-back-able**:
  every stylesheet is written against an old-browser baseline (see
  [0007](0007-compat-css-is-the-source.md)).

## Consequences

- Justifies server-side rendering and htmx
  ([0002](0002-server-side-rendering.md), [0003](0003-htmx-for-partial-updates.md)).
- Every new feature is evaluated against the support floor; modern CSS
  borrowed from the upstream template is a recurring risk to re-audit.
- We must be honest about what the architecture actually supports rather than
  claiming "2015" loosely.

## Alternatives considered

- **Accept a ~2020 floor and build a conventional SPA.** Rejected: it abandons
  the oldest target devices, which are the entire reason the project exists.
