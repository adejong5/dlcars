<!-- Copied from docs/site-file/charts.md by tools/sitedocs; edit that file, not this one. -->

# Charts

A `chart` section is the [LCARdS](https://github.com/snootched/LCARdS) chart
card: the same settings, the same defaults and the same drawing. LCARdS's
own chart code draws it, with [Apache ECharts](https://echarts.apache.org),
on the server: at the size of its place on the console, as a finished SVG
drawing, so charts run on the same old browsers as every other section
([decision 0013](https://github.com/adejong5/dlcars/blob/main/decisions/0013-echarts-in-quickjs.md)). A chart from
an LCARdS dashboard pastes into a section, and LCARdS's chart documentation
applies; [How charts compare with LCARdS](#how-charts-compare-with-lcards)
lists what Duotronic LCARS leaves out.

![Charts in mock mode: two temperatures with warm and cold thresholds over bands where the thermostat heated and cooled, power as an area with load on a second axis, a week of daily energy as columns, and a timeline of a thermostat, a light and a door](https://github.com/adejong5/dlcars/blob/main/docs/img/charts.webp)

```yaml
- heading: Temperature
  type: chart
  yaxis:
    - { min: 10, max: 30 }
  style:
    thresholds:
      - { value: 26, label: Warm }
      - { value: 14, label: Cold, color: blue, dash: true }
  sources:
    - { entity: sensor.bridge_temperature, name: Bridge, unit: "°C" }
    - { entity: sensor.outside_temperature, name: Outside, unit: "°C" }
```

A chart's `sources` are what it shows, one series each: an entity, and how
to read and draw it. They take [presets](presets.md) like other sections'
items: a preset's `name`, `unit`, `float_precision`, `color` and `states`
apply to a source.

Without `graph_span` a chart shows the last 24 hours, up to now. It is drawn
again about as often as a pixel's worth of time passes: every 15 seconds for
a short span, every 5 minutes for a week.

A chart is `12rem` high, axes and legend included, so it grows and shrinks
with the console's text. `height` changes it: a number is pixels, as in
LCARdS (`height: 200`), or write a length in `px`, `rem`, `em` or `vh`
(`16rem`, `30vh`). On a timeline the rows share the height.

A chart's text follows the console's text too: its axes and labels are
three quarters of the page's text size, and its legend a little larger. A
narrow chart's text is smaller, so its legend keeps to one row.

## Chart types

`chart_type` sets how the sources are drawn; a source's `type` draws that
one differently, so one chart can show columns and a line. LCARdS's 3D
charts (`bar3D`, `surface`, `scatter3D`) need WebGL in the browser, so
Duotronic LCARS can't draw them.

**Time charts** plot each source over the window:

| `chart_type` | Shows |
|---|---|
| `line` | Values over time as lines (the default). |
| `area` | Lines with the area below them filled. |
| `column` | Vertical bars, one per reading: group the source, or plot statistics, for one per hour or day. |
| `bar` | Horizontal bars, one per reading, labeled with its time: group it so there are only a few. |
| `scatter` | Each reading as a point. |
| `heatmap` | A row per source, each bucket shaded from that row's lowest value to its highest: group the sources. |
| `rangeBar` | A timeline: a row per entity, a bar for each stretch of one state, such as a thermostat heating, a light on, a door open ([Timelines](#timelines)). |
| `rangeArea`, `candlestick`, `boxPlot` | Several values per bucket: a low-to-high band, open-high-low-close candles, or the spread ([Range charts](#range-charts)). |
| `themeRiver` | Every source as a band flowing along the time axis, stacked around a middle line: how a whole is made up over the day. |
| `calendar` | Days laid out like a wall calendar, each shaded by its value: one source with one value per day. |
| `polarBar` | A 24-hour clock: a bar per hour of the day, as long as that hour's value over the window; use a span of several days. |

**Current-value charts** show each source's value now ([Current values](#current-values)):

| `chart_type` | Shows |
|---|---|
| `pie`, `donut` | Each source as a slice: where the power is going right now. |
| `polarArea` | Each source as a slice of the same angle, reaching as far out as its value. |
| `radialBar` | A ring per source, filled as far as its value lies in its range: batteries, a tank, humidity ([Gauges](#gauges)). |
| `gauge` | A dial with ticks and a needle per source, the value large in the middle ([Gauges](#gauges)). |
| `radar` | Each source as a spoke: rooms compared. |
| `treemap` | Each source as a rectangle as big as its value. |
| `barRace` | A bar per source, highest first. |
| `sunburst` | Rings: each source a slice inside the rings its `path` names ([Sunbursts](#sunbursts)). |
| `sankey` | Boxes and flows: supplies into the house, the house out to its rooms ([Sankeys](#sankeys)). |

## Where the data comes from

- **History** (the default): every state Home Assistant recorded for the
  entity. It suits hours to days, and is kept as long as the recorder keeps
  history (10 days by default). On/off states (`on`/`off`, `open`/`closed`)
  plot as 1 and 0; other words leave a gap.
- **Long-term statistics** (`statistics: { type, period }`): Home Assistant's
  own summaries, kept for good. They suit weeks and months, and sensors with
  a `state_class` (most energy, power and climate sensors). `type: change`
  with `period: day` gives a meter's use per day.

```yaml
- heading: Energy per day
  type: chart
  chart_type: column
  graph_span: 7d
  sources:
    - entity: sensor.energy_consumption
      unit: " kWh"
      statistics: { type: change, period: day }
```

> [!TIP]
> **Draw long charts that add readings up from statistics**
>
> A line, area, column, bar or scatter chart is thinned to the pixels it
> has, so a week of a busy sensor draws quickly. A heatmap, calendar,
> candlestick, box plot, range chart, ThemeRiver or polar bar chart, and a
> source with `group_by`, adds up every reading instead. Over more than two
> days, give the source `statistics: { period: hour }` (or `5minute`):
> `dlcars check` warns otherwise. A source that brings more than 20,000
> readings shows **TOO MANY READINGS**, and the log names it.

Durations are a number and a unit: `30s`, `30min` (or `30m`), `6h`, `2d`,
`1w`, `1mo`, `1y`; plurals and decimals (`2days`, `1.5h`) work too.

## Grouping

`group_by` combines the readings in each time bucket into one value, drawn
at the bucket's start: hourly averages, or a meter's use per hour with
`func: delta`.

| `func` | Each bucket shows |
|---|---|
| `avg` | The average (the default) |
| `min`, `max`, `median` | The lowest, highest or middle reading |
| `sum` | The total |
| `first`, `last` | The first or last reading |
| `delta` | How much the value changed within the bucket |
| `diff` | How much it changed since the previous bucket |
| `minmax`, `ohlc`, `box` | Several values, for a [range chart](#range-charts) |

`fill` decides empty buckets: `last` repeats the last value (`delta`, `diff`
and `sum` give 0), `null` leaves a gap, `zero` gives 0.

## Value axes

A time chart's sources share one value axis, on the left, fitted to their
values. `yaxis` fixes its range (`- { min: 0, max: 100 }`), or gives
sources with very different ranges, such as a temperature and a humidity,
an axis each: every source names its axis with `yaxis_id`, or uses the
first.

```yaml
- heading: Hall
  type: chart
  yaxis:
    - id: temperature
    - { id: humidity, opposite: true, min: 0, max: 100, decimals: 0 }
  sources:
    - { entity: sensor.hall_temperature, name: Temperature }
    - { entity: sensor.hall_humidity, name: Humidity, yaxis_id: humidity }
```

| Axis setting | Meaning |
|---|---|
| `id` | The name sources give in `yaxis_id`; required with several axes. |
| `opposite` | `true` labels the axis on the right. |
| `min`, `max` | Fix the axis's range; default fitted to its sources. |
| `decimals` | Decimal places in its labels, 0–6; default as many as the step needs. |
| `show` | `false` hides the labels; its sources are still scaled to it. |

The grid lines follow the first axis. Several axes on one side stand side by
side. With more than one axis, each shows its sources' unit when they all
share one. Thresholds and the zero line are values on the first axis.

## State bands

`state_bands` shades an entity's states behind the sources, a band for each
stretch of time it held one: a thermostat heating behind its temperature, a
window open behind the humidity.

```yaml
- heading: Hall temperature
  type: chart
  state_bands:
    - entity: climate.hall
      attribute: hvac_action      # what it did, not its mode
      states: [heating, cooling]
      min_duration: 10min
      label: true
  sources:
    - { entity: sensor.hall_temperature, name: Hall }
```

| Band setting | Meaning |
|---|---|
| `entity` | The entity whose states are shaded (required). |
| `attribute` | Shade this attribute's values instead of the state, such as `hvac_action`. |
| `states` | The states to shade: exact states, and `active`, `inactive`, `unavailable`; default `[active]`. |
| `min_duration` | A state shorter than this joins the one before. |
| `color` | One [color](colors.md), or a color per state or class: `{ heating: orange, inactive: gray, default: blue }`. |
| `opacity` | How strongly the bands are shaded, 0–1; default `0.2`. |
| `label` | `true` writes the state at the top of each band wide enough for it. |

Without `color`, bands take Home Assistant's state colors, as its history
timeline does: heating (and `heat`) orange, cooling (and `cool`) blue,
other states the chart colors in turn, and inactive states the inactive
color. The last band runs to now.

## Timelines

A `rangeBar` chart draws one row per source, colored as Home Assistant's
history timeline colors states: `heat` orange, `cool` blue, other active
states the chart colors in turn (the same state the same color on every
row), inactive states (`off`, `closed`, `locked`, `idle`) the inactive
color. Which states count as active follows Home Assistant: a lock is
active when unlocked, a cover when not closed, a thermostat in every mode
but `off`.

```yaml
- heading: Activity
  type: chart
  chart_type: rangeBar
  sources:
    - { entity: climate.hall, name: Hall, min_duration: 10min }
    - { entity: media_player.lounge, name: Lounge, states: [active] }
    - { entity: binary_sensor.front_door, name: Door, states: { on: Open, off: Closed } }
```

`min_duration` folds a state shorter than it into the one before, so a
thermostat flickering for seconds doesn't fill the row. `states` draws only
the states it lists, and leaves gaps for the rest. Bars are labeled with
the state as Home Assistant stores it (`on`, `heat`); write `states` as a
mapping to give them words.

## Range charts

`rangeArea`, `candlestick` and `boxPlot` charts draw several values per
time bucket, so each source groups its readings with the `func` the chart
needs. A `rangeArea` can also plot long-term statistics, with no grouping:
each period's minimum to maximum.

| `chart_type` | Draws | Each source's `group_by.func` |
|---|---|---|
| `rangeArea` | A band from each bucket's lowest reading to its highest | `minmax`, or `statistics` |
| `candlestick` | A candle per bucket: open, high, low and close | `ohlc` |
| `boxPlot` | A box per bucket: the spread of its readings | `box` |

```yaml
- heading: Outside
  type: chart
  chart_type: candlestick
  graph_span: 2d
  sources:
    - entity: sensor.outside_temperature
      group_by: { func: ohlc, duration: 3h }
```

## Current values

![A gauge of two cores' usage with their values in the legend, and a donut of where the power goes](https://github.com/adejong5/dlcars/blob/main/docs/img/value-charts.webp)

A current-value chart shows each source's value now, not its history: the
entity's current state, redrawn as soon as it changes. A source with
`statistics` shows the latest period instead (`type: change` with
`period: day` is today's use so far), and one with `group_by` the latest
bucket. The legend names each source in its color; `style.legend.show`
turns it on or off.

```yaml
- heading: Power draw
  type: chart
  chart_type: donut
  sources:
    - { entity: sensor.galley_power, name: Galley }
    - { entity: sensor.sickbay_power, name: Sickbay }
    - { entity: sensor.holodeck_power, name: Holodeck }
```

A pie's slices run clockwise from the top, in source order, so the pie
shows how a total is shared: give it several sources, since a pie of one
value is a full circle. A radar's spokes share one scale, 0 to just above
the highest value unless `style.radar` sets `min` and `max`.

### Gauges

A `radialBar` chart draws a ring per source on one shared track, the first
on the outside, each filled as far as its value lies between
`style.gauge`'s `min` and `max`, which every ring in it shares. Without
them the range is 0 to 100, which suits percentages: batteries, humidity, a
tank's level. Give values with different ranges a chart each.

```yaml
- heading: Batteries
  type: chart
  chart_type: radialBar
  style:
    gauge: { start_angle: -135, end_angle: 135 }
  sources:
    - { entity: sensor.phone_battery, name: Phone }
    - { entity: sensor.tablet_battery, name: Tablet }
```

A `gauge` chart is a dial with ticks and a needle per source, from
`style.gauge`'s `min` to `max` (default 0 to 100), the arc `-135` to `135`
unless it says otherwise.

| `style.gauge` setting | Meaning |
|---|---|
| `start_angle`, `end_angle` | Where the arc starts and ends, in degrees clockwise from the top (−360 to 360). A radial bar's default, `-90` to `90`, is a half circle; `-135` to `135` (a gauge's) leaves a gap at the bottom; `0` to `360` is a full ring. |
| `min`, `max` | The range; default 0 to 100. |
| `hollow` | `radialBar`: the empty middle, as a percentage of the radius (0 to 95); default `65`. Lower makes thicker rings; `0` fills to the center. |
| `total` | `radialBar`: `true` shows the sum of several rings in the middle. |
| `percent` | `radialBar`: `true` shows each value as a percentage of its range, rounded: 300 of a 0–400 tank reads 75%. |

A single ring shows its name and value in the middle, the value in orange
(a theme's `--chart-value-color`) to one decimal place unless the source
sets `float_precision`. Several rings leave the middle empty, unless
`total` asks for their sum; the legend carries their values.

### Sunbursts

A `sunburst` chart puts its sources in rings, each a slice as big as its
value inside the rings its `path` names, from the middle out. In LCARdS the
rings can come from each entity's floor and area in Home Assistant; Duotronic LCARS
doesn't read those, so give each source a `path`. A source without one goes
under Other.

```yaml
- heading: Power by deck
  type: chart
  chart_type: sunburst
  sources:
    - { entity: sensor.galley_power, name: Galley, path: [Deck 2] }
    - { entity: sensor.sickbay_power, name: Sickbay, path: [Deck 2] }
    - { entity: sensor.bridge_power, name: Bridge, path: [Deck 1] }
```

### Sankeys

A `sankey` chart shows where power or energy goes. Each source is a box as
big as its value: `part_of` puts it inside another box, `feeds` makes it a
supply flowing into one. A `part_of` name that no source has becomes a box
of its own, as big as what is inside it; boxes left at the top stand side
by side under a Total box, and a supply with `feeds: Total` feeds them all.

```yaml
- heading: Power flow
  type: chart
  chart_type: sankey
  sources:
    - { entity: sensor.grid_power, name: Grid, feeds: Total }
    - { entity: sensor.solar_power, name: Solar, feeds: Total }
    - { entity: sensor.fridge_power, name: Fridge, part_of: Kitchen }
    - { entity: sensor.kettle_power, name: Kettle, part_of: Kitchen }
    - { entity: sensor.bridge_power, name: Bridge }
```

## Refresh

A chart over time is drawn again on a timer: about a pixel's worth of its
`graph_span`, from 15 seconds to 5 minutes. A pie, donut or gauge is drawn
again as soon as one of its entities changes, and every minute besides.
`refresh` changes both:

```yaml
- type: chart
  chart_type: line
  graph_span: 2h
  refresh: 10s            # drawn every 10 seconds
  sources: [{ entity: sensor.demo_temperature }]
- type: chart
  chart_type: gauge
  refresh: 30s            # a power meter that changes every second, drawn at most every 30
  sources: [{ entity: sensor.demo_power }]
```

- **Over time:** the chart is drawn again every `refresh`. Under 10
  seconds, the server makes a new drawing only when a state has changed, or
  every 10 seconds as time moves along.
- **Pies, donuts and gauges:** a change draws the chart again once `refresh`
  has passed since its last drawing, with the latest state, at the next
  multiple of `refresh` on the clock, so every console draws it together.
- Any time more than nothing is allowed, up to `1d`. A short one costs
  the server a drawing, and every console showing the chart a redraw,
  that often.
- `refresh` may be a [template](templates.md), such as one that slows the
  charts down when a console runs on battery: its new result takes effect
  at the chart's next drawing.

A slider's `refresh` works as a pie's: [Sliders](sliders.md).

## Settings

<!-- generated: chart-section -->
| Setting | Required | Meaning |
|---|---|---|
| `chart_type` |  | What the chart draws: `line`, `area`, `column`, `bar`, `scatter`, `rangeArea`, `candlestick`, `boxPlot`, `rangeBar`, `heatmap`, `calendar`, `themeRiver`, `polarBar`, `pie`, `donut`, `polarArea`, `radialBar`, `gauge`, `radar`, `treemap`, `sunburst`, `sankey`, `barRace`; default `line`. |
| `graph_span` |  | How much time it shows, up to now: `30min`, `6h`, `2d`, `1w`; default `24h`. |
| `refresh` |  | How often the chart is drawn again: `30s`, `2min`, `0.5s`; any time more than nothing, up to `1d`. A chart over time is drawn again this often (default about a pixel's worth of its `graph_span`, from 15 seconds to 5 minutes); a pie, donut or gauge, drawn again as its entities change, at most this often (default at once). A [template](templates.md#where-they-go) takes effect at its next drawing. A short one costs the server a drawing, and each console showing the chart a redraw, that often ([Refresh](charts.md#refresh)). |
| `height` |  | The chart's height, axes and legend included: a number of pixels, or a length in `px`, `rem`, `em` or `vh`; default `12rem`. A [template](templates.md#layout-settings) reloads the pages it lays out: use one sparingly. |
| `yaxis` |  | The value axes, each `{ id, show, opposite, min, max, decimals }`; sources pick one with `yaxis_id`, or use the first. One axis needs no `id`. `opposite: true` puts an axis on the right ([Value axes](charts.md#value-axes)). `min` and `max` may be templates. |
| `state_bands` |  | Shade an entity's states behind the series, each `{ entity, attribute, states, min_duration, color, opacity, label }`; default its active states at 0.2 ([State bands](charts.md#state-bands)). |
| `style` |  | How it looks: [below](#style). |
| `sources` | yes | What it shows: [below](#sources). |
<!-- end generated -->

### Style

<!-- generated: chart-style -->
| Setting | Required | Meaning |
|---|---|---|
| `thresholds` |  | Lines across the chart at values, each `{ value, label, color, dash }`; default color the alert red. `value`, `label` and `color` may be templates. |
| `zero_line` |  | `true` draws a dashed line at 0. |
| `legend` |  | `{ show }`: each series' name, color and latest value; default shown when there are two or more, and on a pie, donut or polar area. |
| `gauge` |  | `gauge` and `radialBar`: `{ start_angle, end_angle, min, max }`, and for `radialBar` `{ hollow, total, percent }`. The arc runs clockwise from `start_angle` to `end_angle`, degrees from the top, -360–360; default `-135` to `135` on a gauge, `-90` to `90` on a radial bar. The range runs `min` to `max`; default 0 to 100. `hollow` is a radial bar's empty middle, percent of the radius, 0–95; default `65`. `total: true` shows the sum of the rings in the middle; `percent: true` shows each value as a percentage of the range, rounded ([Gauges](charts.md#gauges)). |
| `radar` |  | `radar`: `{ min, max }`, the scale every spoke shares; default 0 to just above the highest value. |
<!-- end generated -->

### Sources

Each source is one series:

<!-- generated: chart-sources -->
| Setting | Required | Meaning |
|---|---|---|
| `entity` | yes | The Home Assistant entity id, like `sensor.outside_temp`, or a [template](templates.md#an-entity-written-as-a-template) that names one. |
| `preset` |  | One [preset](presets.md) name, or a list applied in order; a preset's `name`, `unit`, `float_precision`, `color` and `states` apply. |
| `name` |  | Its name in the legend and labels, drawn in capitals; default the entity's friendly name. |
| `unit` |  | Its unit; default the entity's. |
| `float_precision` |  | Decimal places, 0–6. |
| `color` |  | Its [color](colors.md); default the next chart color; on a `rangeBar`, every active state's. |
| `type` |  | Draw it as `line`, `area`, `column`, `bar`, `scatter`; default the chart's `chart_type`. |
| `curve` |  | The line: `smooth`, `straight`, `stepline`, `monotoneCubic`; default `smooth`. |
| `stroke_width` |  | Line width, 0–20; default 2. |
| `stroke_dash` |  | Dash length, 0–20; default 0, a solid line. |
| `opacity` |  | Fill opacity, 0–1; default 0.7. |
| `statistics` |  | Plot long-term statistics: `{ type, period }`, type `mean`, `min`, `max`, `sum`, `state`, `change` (default `mean`), period `5minute`, `hour`, `day`, `week`, `month` (default `hour`). |
| `group_by` |  | Combine readings into time buckets: `{ duration, func, fill }`, func `avg`, `min`, `max`, `median`, `sum`, `first`, `last`, `delta`, `diff`, `minmax`, `ohlc`, `box` (default `avg`; `minmax`, `ohlc` and `box` are for `rangeArea`, `candlestick` and `boxPlot`), fill `last`, `null`, `zero` (default `last`). |
| `states` |  | `rangeBar`: the states to draw, a list of exact states and `active`, `inactive`, `unavailable`, `above:N`, `between:N:M`; default every state. A mapping gives the words on their bars too, drawn in capitals: `{ on: Open, off: Closed }`. |
| `min_duration` |  | `rangeBar`: states shorter than this join the one before, like `10min`. |
| `yaxis_id` |  | Plot it on the `yaxis` with this `id`; default the first. |
| `path` |  | `sunburst`: the rings it sits in, from the middle out, like `[Deck 1, Bridge]`. |
| `feeds` |  | `sankey`: the box it supplies, like `House` (a supply, drawn on the left). |
| `part_of` |  | `sankey`: the box it is part of, like `Kitchen`. |
<!-- end generated -->

Sources take the chart colors in order unless they set `color`: orange,
blue, yellow, green, light orange and light blue, the colors LCARdS uses. A
theme may change them ([Themes](https://lcars.duotronic.dev/design/themes#writing-a-theme)).

## How charts compare with LCARdS

LCARdS's own chart code draws Duotronic LCARS's charts, at the release
`tools/lcardscharts` pins, so the types, settings, data sources, defaults,
colors and drawing are LCARdS's. A chart section takes the part of the
LCARdS chart card that suits a wall console:

- **No tooltip, zoom or animation.** The chart is a still drawing; a
  sunburst can't be clicked into.
- **Time charts update with each redraw**, not with every state change. A
  current-value chart does redraw with every change.
- **Colors are the theme's.** The color names LCARdS reads (HA-LCARS's
  `--lcars-*` and Home Assistant's state colors) are the theme's chart
  colors ([Themes](https://lcars.duotronic.dev/design/themes#writing-a-theme)).
- **No 3D charts**: they need WebGL.
- **Home Assistant's floors and areas aren't read**, so a sunburst's rings
  come from `path`, and a sankey's boxes from `part_of` and `feeds`.
- **State words**: a timeline's bars show the stored state, where LCARdS
  shows Home Assistant's translation; a `states` mapping gives the words.

Not yet: `span` alignment to the calendar, plotting a source from an
attribute, sources from a `target` or an LCARdS data source, colors by
value, and LCARdS's other `style` settings.
