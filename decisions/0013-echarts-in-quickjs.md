# 0013 — Charts drawn by ECharts and LCARdS's chart code, in QuickJS

- **Status:** Accepted
- **Date:** 2026-12-06
- **Builds on:** [0001](0001-old-hardware-is-a-primary-constraint.md),
  [0002](0002-server-side-rendering.md), [0012](0012-history-charts.md)
- **Supersedes:** how [0012](0012-history-charts.md) draws charts

## Context

Duotronic LCARS's charts follow [LCARdS](https://github.com/snootched/LCARdS)'s
chart card ([0012](0012-history-charts.md)): its options, defaults and
colours, so a chart carries between a wall console and Home Assistant's own
screens. LCARdS draws with [Apache ECharts](https://echarts.apache.org), and
turns its card config into ECharts options in plain functions
(`buildChartOptions` and the history, statistics and span helpers around
it).

A drawing of Duotronic LCARS's own can match LCARdS only by copying each of its
choices by hand: axis ticks, gauge geometry, label placement, the colours of
timeline states. Every LCARdS release can move one of them.

ECharts renders on a server: with `ssr: true` and the SVG renderer it
returns the chart as an SVG string, with no DOM. That needs a JavaScript
engine in the Go server. The binary is static and built for arm/v6, arm/v7,
arm64 and amd64 ([0005](0005-server-side-ha-and-deployment.md)), so the
engine can't need cgo or a second process to install.

## Decision

- **ECharts and LCARdS's chart code draw every chart**, on the server. A
  chart section becomes LCARdS's chart card config (`internal/chart`), with
  the entities' states and their history or statistics, and the bundle
  returns ECharts' SVG.
- **The engine is QuickJS, compiled to Go** (`modernc.org/quickjs`): no cgo,
  every release platform. A small pool of engines (`internal/echarts`)
  draws charts in turn; each has a time limit, and one that fails is
  replaced.
- **LCARdS's code is bundled unmodified**, at a pinned release, with ECharts
  and shims for the browser globals they read (`tools/lcardscharts`, built
  with Node and esbuild). The bundle, `internal/echarts/charts.js`, is
  committed and embedded in the binary; CI builds it again and fails if it
  differs. Moving to a new LCARdS release is a change of one pin.
- **Colours are the theme's**: LCARdS reads CSS variables, which the server
  answers from the theme's stylesheets (`render.ThemeVars`); Duotronic LCARS's
  stylesheet maps LCARdS's and Home Assistant's colour names onto its chart
  roles.
- **The browser gives the size.** A chart's box asks for its drawing when the
  page loads, with its width and height, and again on its refresh; a pie,
  donut or gauge also when one of its entities changes (an SSE event that
  only prompts the request). Drawings are kept per size until a reading
  changes or the refresh is due.
- **The SVG is made safe for the page**: ECharts' element ids are prefixed
  with the chart's, and its `url(#id)` references go through the page's
  address, because `<base href>` breaks fragment references.

## Consequences

- Charts look and behave as LCARdS's do, including whatever a release
  changes, without a change to Duotronic LCARS's drawing.
- The browser still receives plain SVG: clip paths, text and paths, which
  the old-browser baseline draws. Nothing runs in the browser but the few
  lines that add the size to a request.
- The binary grows by about 4 MB. A chart takes tens of milliseconds to draw
  (a few hundred for an engine's first); a slow board draws the same charts
  more slowly, not the browser.
- Building the bundle needs Node and git; building Duotronic LCARS does not.
- Site-file settings LCARdS has no place for are gone: a gauge's range is the
  section's, shared by every gauge in it.
- The bundle includes ECharts' radar, treemap, sankey, sunburst, calendar
  and candlestick charts, so the site file can offer LCARdS's other chart
  types without a new drawing.

## Alternatives considered

- **Keep drawing in Go, matching LCARdS by hand.** No engine, but a
  permanent chase after each LCARdS release. Rejected.
- **Node beside the server.** The fastest engine (a few milliseconds a
  chart), but a second runtime of about 150 MB in every image and the add-on,
  and a process to supervise. Rejected.
- **goja** (a JavaScript engine in Go). No cgo, but about 40% slower than
  QuickJS on the same charts. Rejected.
- **ECharts in the browser.** Breaks [0002](0002-server-side-rendering.md)
  and [0001](0001-old-hardware-is-a-primary-constraint.md). Rejected.
- **The server guesses the size** from the layout. Wrong whenever the
  console, columns or zoom differ from the guess, and a chart's text scales
  with a stretched drawing. Rejected.
