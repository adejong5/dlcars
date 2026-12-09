# 0016 — Each dashboard has a fixed screen size; the server resolves the stylesheets for it

- **Status:** Accepted
- **Date:** 2026-12-06
- **Builds on:** [0001](0001-old-hardware-is-a-primary-constraint.md),
  [0007](0007-compat-css-is-the-source.md), [0008](0008-site-file.md)

## Context

A dashboard is made for one console: a wall tablet, a smart display or a
monitor, whose size is known when the page is written. Its layout filled the
screen with no scrolling only from 1500px wide up. Below that the theme's
normal layout took over and the page scrolled, so on the common tablet sizes
(1280×800, 1024×600, 800×480) a page ran to two or three screens. Above 1080
pixels tall nothing grew with the screen.

The theme sizes everything from the window: about 70 `@media` width and height
queries and `vw`/`vh` units throughout. A page laid out for one size and shown
in another window (a desktop browser while you build it, a tablet whose
browser bar takes some height) picks its sizes from that window, not from the
console it was made for.

The Core's own pages are different: they're opened from anywhere, phones
included, and should fit the window.

## Decision

- **Each page has a `screen`**, `WIDTHxHEIGHT` in CSS pixels, default
  `1920x1080`. It's the size the page is laid out for and fills with no
  scrolling.
- **The server resolves the stylesheets for that size.** A dashboard loads
  its stylesheets from `/_/static/WxH/`, where each `@media` block is decided
  for W×H (kept in place or dropped) and each viewport unit becomes px. The
  browser lays the page out exactly as it would in a W×H window, whatever
  window it's in. The resolver knows only the forms the stylesheets use,
  single `(min|max)-(width|height)` conditions in px, and fails on any other,
  so a new form can't be misread.
- **The frame draws the page at its size and scales it to the window**,
  centered, with a few lines of ES5 and a prefixed `transform`.
- **Height queries in the component layer compact the frame** on screens
  under 1080px tall, in three steps (under 1080, 800 and 600px), since the
  theme sizes its frame by width alone: the banner, the controls under it,
  the header panels, the elbows' curves and bars, the left column's width
  and tabs, and the content's text (the root font size, on a dashboard's
  `html.sized`) with the pills and meters. A narrow screen keeps the theme's
  frame values where they are smaller. The left column's panels shrink to fit any height.
- **The Core's pages use the plain stylesheets** and fit the window, with
  narrow-screen rules for phones that don't apply to dashboards.

## Consequences

- A page shows the same on its console and in a desktop browser, and whether
  it fits is decided once, at its size.
- A page 1080px tall or taller is laid out by the theme alone, as before; the
  compact rules touch only shorter ones.
- No browser feature beyond the baseline is needed: the resolved stylesheets
  are plain CSS, and `transform` with its `-webkit-` prefix is old.
- Content still has to suit the size: a page written for 1920×1080 overflows
  at 800×480 and must be split.
- A page set to the wrong size looks too small or too large, scaled to fit;
  the Pages tab shows each page's size.

## Alternatives considered

- **One layout that adapts to any window, with no setting.** A page that
  fits one console would clip on a smaller one, and the preview on a desktop
  wouldn't match the console.
- **The page's width in the viewport meta tag.** Mobile browsers would then
  lay out at that width, but desktop browsers ignore the tag, heights aren't
  covered, and it depends on each kiosk browser honoring it.
- **Width breakpoints copied to classes the server sets.** Every theme rule
  in a media query would need a second, class-scoped copy with a higher
  specificity than the original, changing which rules win.
- **A size per console** instead of per page. Pages are written for a
  console, and one console may show pages of different sizes; a per-console
  default can come later.
