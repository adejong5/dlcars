# 0017 — Sliders drawn and set by LCARdS's slider card, in QuickJS

- **Status:** Accepted
- **Date:** 2026-12-07
- **Builds on:** [0001](0001-old-hardware-is-a-primary-constraint.md),
  [0002](0002-server-side-rendering.md), [0003](0003-htmx-for-partial-updates.md),
  [0013](0013-echarts-in-quickjs.md)

## Context

A light's brightness, a cover's position, a fan's speed or a volume is a
value people set, not a switch. The site file had no way to set one.

[LCARdS](https://github.com/snootched/LCARdS)'s slider card does: twelve
presets (pills, rulers, shaped bars, rings, Picard-era columns), each
drawn as SVG, over the domains Home Assistant can set a number on, with the
service call for each. Its drawing is a Lit component: config processing
(presets, theme tokens, validation), a pure component function per look
that returns an SVG shell, then the card filling in pills, ticks, ranges,
borders and text, with a few DOM changes after it renders. How a touch
becomes a value (a ruler, an upright slider, an angle around a ring) and a
value becomes a service call is in the same class.

Copying it means matching each preset's geometry and every service rule by
hand, and following them through every LCARdS release: the chase
[0013](0013-echarts-in-quickjs.md) turned down for charts. Running LCARdS in
the console's browser needs a modern browser.

## Decision

- **LCARdS's slider card draws every slider, on the server**, unmodified, at
  a pinned release, in the QuickJS engines charts use (`internal/jsvm`). The
  bundle (`tools/lcardsslider`, built with Node and esbuild) stands in for
  Lit with a template-to-string renderer, and for the DOM with linkedom; the
  card's editor, its animation library and other browser-only packages are
  stubbed out. `internal/slider/slider.js` is committed and embedded in the
  binary; CI builds it again and fails if it differs.
- **A slider section is LCARdS's slider card config**: `entity`, `preset`,
  `component`, `control`, `style`, `text`, in LCARdS's words. LCARdS checks
  them; the site file refuses the keys that need LCARdS in the browser
  (`tap_action`, `rules`, `animations` …) with a reason.
- **The browser gets a drawing and a transparent control over it**, where
  LCARdS puts its own: a native range input, or for an upright slider and a
  ring a box that reports where it is touched, as fractions of its box.
- **LCARdS sets the value.** Each move posts the value or the touch point;
  the server has LCARdS work out the value and the service call it would
  make, checks the call is for the slider's own entity and domain, makes
  it, and answers with the drawing. A ring's drag also sends the last value
  the server gave it, which LCARdS uses to keep a drag past an end there.
- **Dragging sends a value at most five times a second** where LCARdS's
  `live_update` says to (a light, by default), and always when let go. The
  page throttles the posts itself, so the value it was let go at is always
  sent; while a slider is held it drops the redraws its entity's changes
  prompt, which would replace the control under the finger.
- **The drawing is a still**: the value LCARdS would tween to, not a frame of
  the tween.

## Consequences

- Sliders look and behave as LCARdS's do, presets and service calls
  included, and follow its releases with a change of one pin.
- The browser receives SVG and a range input or a plain box, which the
  old-browser baseline handles, and a few lines of script that send the
  size and the touch point. A ring's fill is dashed in the path's own units
  rather than a `pathLength`, which Safari reads only from version 14, and
  the script uses pointer events where the browser has them and touch and
  mouse events where it doesn't (Safari before 13).
- Each move is a round trip. A drawing takes 35 to 125 milliseconds of CPU
  on a 2014 desktop processor, depending on the preset (a ring is quickest,
  the Picard sliders slowest), so the fill follows the finger at about the
  rate the value is sent; a slow board sends fewer values while dragging.
  The text shows the entity's state as Home Assistant reports it, as in
  LCARdS.
- An engine takes about 30 MB once it has drawn; there are at most two. It
  is replaced after 1,000 drawings, because QuickJS keeps a few kilobytes of
  each. The bundle replaces `WeakMap`, whose entries QuickJS never frees when
  the value refers back to the key, as linkedom's do.
- The binary grows by about 1.5 MB. Building the bundle needs Node and git;
  building Duotronic LCARS does not.
- A `[[[ … ]]]` template in a slider's text or style runs in the server's
  engine, with the slider's own entity and the entities its settings name
  (`{states.…}` tokens, `states['…']`), which the server finds in the site
  file and redraws it for. The glue hands LCARdS a `hass.states` that notes
  each other entity asked for (a template that builds an id) and what is
  read of each (its state, attributes by name, or all of it), and the
  server draws the slider again with it and follows that part of it until
  a drawing no longer asks for it, as LCARdS only looks entities up one at
  a time. The site file is the admin's, so it is trusted
  as its other settings are; each draw has a time limit.

## Alternatives considered

- **Copy the presets into Duotronic LCARS's own templates.** No engine, but the
  same permanent chase as charts, and twelve geometries to keep matching.
  Rejected.
- **Run LCARdS in the browser.** It needs custom elements, modules and
  newer CSS than the consoles have. Rejected by
  [0001](0001-old-hardware-is-a-primary-constraint.md).
- **Draw on the server and set the value in the browser.** Each preset's
  touch-to-value rules (a ring's angle, inverted and stepped ranges) would
  be copied to the page's script. Rejected: LCARdS works out the value.
