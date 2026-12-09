# 0012 — History charts drawn by the server, following LCARdS

- **Status:** Accepted; how charts are drawn is superseded by
  [0013](0013-echarts-in-quickjs.md)
- **Date:** 2026-12-04
- **Builds on:** [0001](0001-old-hardware-is-a-primary-constraint.md),
  [0002](0002-server-side-rendering.md), [0007](0007-compat-css-is-the-source.md)

## Context

A dashboard often needs to show how a value moved, not only where it is now:
a day of temperatures, a week of energy, when a thermostat ran. Charting
libraries draw in the browser with JavaScript (Chart.js, ApexCharts,
uPlot), which is what Duotronic LCARS avoids
([0002](0002-server-side-rendering.md)) and too slow for the hardware it
targets ([0001](0001-old-hardware-is-a-primary-constraint.md)). The Go
libraries that draw on the server produce a finished picture in their own
style, with fixed fonts and colours, which neither looks like LCARS nor
follows a theme.

Many users also run [LCARdS](https://github.com/snootched/LCARdS) cards on
Home Assistant's own screens. Its chart card has a settled set of options
and defaults (chart types, `graph_span`, `statistics`, `group_by`,
`thresholds`, the series colours), and a wall console should look like the
dashboards beside it.

## Decision

- **The server draws every chart.** `internal/chart` turns a chart section
  and the history behind it into SVG path data and labels placed in percent.
  The SVG stretches to its box (`preserveAspectRatio="none"`) and its
  strokes keep their width (`vector-effect="non-scaling-stroke"`); the
  labels are HTML, in the LCARS font. Inline SVG and these attributes are
  older than the browser baseline. Colours are inline styles, never
  `url(#id)` references, which `<base href>` breaks.
- **The data comes from Home Assistant's recorder** over the WebSocket the
  server already holds (`history/history_during_period`,
  `recorder/statistics_during_period`), behind `ha.Historian`. The server
  keeps what it has read and asks only for what changed since; long series
  are thinned to each bucket's lowest and highest value, so spikes survive
  and the browser never sees raw history.
- **Time charts refresh by polling**, every 15 seconds to 5 minutes
  depending on the span (about a pixel's worth of time), not with each state
  change. Pies, donuts and gauges show current states, so they are redrawn
  with each change, over the stream that updates every other section.
- **The options and defaults are LCARdS's** wherever a site file can express
  them: its names for chart concepts (`chart_type`, `graph_span`,
  `statistics`, `group_by`, `curve`, `stroke_width`, `stroke_dash`,
  `opacity`, `thresholds`, `zero_line`, `min_duration`), Duotronic LCARS's own
  where a setting exists already (`label`, `unit`, `decimals`, `color`,
  `min`, `max`, `states`). The series colours are roles defaulting to the
  palette colours nearest LCARdS's; the HA-LCARS themes use LCARdS's exact
  values ([0011](0011-ha-lcars-themes.md)).
- **What needs a pointer or a script is left out**: tooltips, zoom and
  animation. The legend shows each series' latest value instead, and is on
  whenever a chart has two or more series, and on every pie and donut.
- **Pies, donuts and gauges keep their proportions**: their drawing is
  scaled evenly into its box, so circles stay round, and a gauge's name and
  value are SVG text inside it.

## Consequences

- Charts cost an old browser one SVG path per series and a few dozen
  positioned labels, redrawn every few minutes; no library is loaded.
- A chart's first draw waits on a read from Home Assistant's recorder; later
  draws read only what is new.
- The chart types, data sources and styling match LCARdS where they exist
  here, so a chart can be carried between the two with few renames.
  Polar area, radar, treemap and range charts and calendar-aligned spans
  are not drawn yet ([Charts](../docs/site-file/charts.md)).
- Smooth lines use monotone curves, which never overshoot the readings; a
  difference from LCARdS's curve that only shows on sharp turns.

## Alternatives considered

- **A JavaScript charting library in the browser.** Breaks
  [0002](0002-server-side-rendering.md) and is slow on the target hardware.
  Rejected.
- **A Go charting library rendering SVG or PNG** (go-analyze/charts,
  gonum/plot). Its own axes, fonts and fixed colours, no timeline, and a
  dependency to fight for an LCARS look. Rejected: the drawing itself is a
  few hundred lines.
- **PNG images rendered on the server.** Colours baked in (no themes),
  blurry text on scaled consoles, and the whole image sent on every refresh.
  Rejected.
- **Plain HTML columns only** (one element per time bucket). Works anywhere,
  but can't draw a line, and costs an old browser far more elements than one
  SVG path. Kept in mind for the timeline, which is HTML because its bars
  carry text.
