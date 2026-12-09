# 0007 — Hand-written old-browser CSS is the source

- **Status:** Accepted; where the look comes from is
  [0018](0018-our-own-lcars-stylesheet.md)
- **Date:** 2026-12-03
- **Driven by:** [0001](0001-old-hardware-is-a-primary-constraint.md)

## Context

Other external LCARS frameworks are written in modern CSS: `clamp()`,
`:has()`, logical properties, flex `gap`, `text-box`. Those features don't
stop a page loading on old browsers, but they break its layout there — and
visual fidelity on old hardware is the point ([0001](0001-old-hardware-is-a-primary-constraint.md)).

Duotronic LCARS also goes well beyond a website look — bezel control clusters,
kiosk sizing, segmented meters, readout stacks — so following another
framework's releases would mean redesigning, not merging.

Two ways to bridge the gap: keep modern sources and generate compatible CSS
from them at build time, or write the served CSS compatibly by hand.

## Decision

- **The served stylesheets are the maintained sources**, hand-written in
  old-browser-approved CSS: `lcars.compat.css` (the look) and
  `components.compat.css` (Duotronic LCARS's component layer). There is no
  build step between what is edited and what is served.
- Every rule meets the ~2017 baseline: `@media` breakpoints instead of
  `clamp()`/`min()`/`max()`, no `:has()`, physical properties instead of
  logical, sibling margins instead of flex `gap`, `grid-gap` instead of grid
  `gap`, no `text-box`.
- **`tools/cssgen` is a validator**: it scans every served stylesheet for
  those features and fails on a hit. `tools/oldcheck` compares every page's
  layout in Chrome 103 with a current Chromium.
- The theme's colour vocabulary (`--<name>` variables and the
  `font-/background-/button-/bullet-*` utility families) is treated as API; themes restyle it, and the demo page documents it.
- The dashboards carry no credit line, so every pixel of a console goes to
  the dashboard; credits for third-party code live in LICENSE.md and the
  README.

## Consequences

- CSS edits are simple (edit the served file, then validate) but must be
  written compat-first; the validator catches anything modern that slips in.
- Ideas from other external LCARS frameworks are ported by hand, not merged.
- The look's class names and DOM structure are load-bearing: the theme
  styles them, so components override in `components.compat.css` rather
  than renaming markup.

## Alternatives considered

- **Keep modern sources and generate the compat CSS.** Keeps syncing with
  another framework easy, but every change goes through a generator, the served file is one
  step removed from what anyone edits, and each modern feature needs its own
  conversion pass. Rejected: syncing with another framework isn't a goal.
- **Ship modern CSS and accept degraded layout on old browsers.** Rejected:
  it defeats the project's reason to exist.
