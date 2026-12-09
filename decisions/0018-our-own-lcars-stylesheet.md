# 0018 — Our own LCARS stylesheet, written from a design specification

- **Status:** Accepted
- **Date:** 2026-12-08
- **Builds on:** [0001](0001-old-hardware-is-a-primary-constraint.md),
  [0007](0007-compat-css-is-the-source.md),
  [0016](0016-fixed-size-dashboards.md)

## Context

Other external LCARS frameworks already style websites in the LCARS look,
but their stylesheets are written for modern browsers, and their licences
may forbid redistributing them. Duotronic LCARS is distributed: as a public
repository, as container images, and as a Home Assistant add-on. The LCARS
design itself (elbows, bars, colour blocks, condensed type) belongs to no
framework; a framework's stylesheet does.

## Decision

- **The look is Duotronic LCARS's own code.** `lcars.compat.css` (the page
  frame, text, basic components, the palette and the `classic` theme), the
  overlays `theme-lower-decks.css`, `theme-lower-decks-padd.css` and
  `theme-nemesis-blue.css`, and the frame's markup are written for this
  project; no other framework's stylesheet or markup is copied or adapted.
- **It was written in a clean room.** A specification of the look as it
  appears on screen (geometry measured across window sizes, colours per part
  and theme, behaviour; no code) and reference screenshots of every page went
  to an implementer who had never seen any other framework's stylesheets,
  and who worked only from those. Screenshot comparison was the acceptance
  test: across seven themes, three sites and nine screen sizes, the result
  differs from the references in under 1% of pixels on average.
- **What is public:** the 24 palette names and their utility classes, the
  component roles, the theme names (`classic`, `lower-decks`,
  `lower-decks-padd`, `nemesis-blue`) and the site file.
- 0007's rules apply: the served stylesheets are the maintained sources,
  written for the ~2017 baseline, with `tools/cssgen` as the validator.

## Consequences

- Duotronic LCARS can be distributed under its own terms; LICENSE.md carries
  no other framework's licence for the look.
- The look's class names are Duotronic LCARS's (`frame`, `sidebar`, `block`,
  `seg-row`, `text-bar`, `btn`, …), so the markup isn't bound to another
  project's structure. The frame's dimensions are custom properties
  (`--bar-width`, `--bar-height`, `--outer-curve`, `--inner-curve`,
  `--divider`, named like LCARdS's elbow settings) that
  `components.compat.css` retunes for dashboards.
- A handful of pages differ from the references by a few pixels (a button
  row at 768px wide, the component demo's toggle).

## Alternatives considered

- **Adapt an external LCARS framework's stylesheet under its licence.**
  Rejected: such terms can forbid redistribution, which every release does.
- **Write it with someone who had read another framework's code.** Cheaper,
  but harder to show that the result is independent of that code.
