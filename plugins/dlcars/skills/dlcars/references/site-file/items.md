<!-- Copied from docs/site-file/items.md by tools/sitedocs; edit that file, not this one. -->

# Items

An item is one live readout: an entity, and how to show it.

```yaml
items:
  - { entity: sensor.uplink, name: Uplink, max: 500, unit: " Mb/s", float_precision: 1, color: violet-creme }
  - { entity: binary_sensor.door, name: Door, preset: [opened, alert_on] }
```

Every item names an `entity`. Which other settings apply depends on the
[section](sections.md) type; a setting written on an item that its type
doesn't use is an error. A chart has `sources` instead, in LCARdS's words
([Charts](charts.md#sources)).

<!-- generated: items -->
| Setting | cells | cascade | bars | meters | readouts | Meaning |
|---|---|---|---|---|---|---|
| `entity` | ✓ | ✓ | ✓ | ✓ | ✓ | The Home Assistant entity id, like `sensor.outside_temp`. |
| `preset` | ✓ | ✓ | ✓ | ✓ | ✓ | One [preset](presets.md) name, or a list applied in order. |
| `name` | ✓ | | ✓ | ✓ | ✓ | The caption, as in Home Assistant and LCARdS. |
| `unit` | ✓ | ✓ | ✓ | ✓ | ✓ | Appended to the value; write `" ms"` for a space. |
| `float_precision` | ✓ | ✓ | ✓ | ✓ | ✓ | Decimal places, 0–6, as LCARdS's chart sources take them. On cells, unset shows the raw state. |
| `min` | | | | ✓ | ✓ | The bottom of the scale; default 0. |
| `max` | | | ✓ | ✓ | ✓ | The top of the scale. Required (directly or from a preset) on bars, meters and readouts. |
| `segment_count` | | | | ✓ | | Meter segments, 2–64; default 16. |
| `segments` | | | | ✓ | ✓ | Colors by value, as Home Assistant's gauge card takes them: a list of `{ from, color }`, each [color](colors.md) from its value up to the next one's; default the theme's level colors, spread from `min` to `max`. |
| `color` | | | ✓ | | | The bar's [color](colors.md). |
| `states` | ✓ | ✓ | | | | Display words for states: `{ on: OPEN, off: CLOSED }`. |
| `alert` | ✓ | ✓ | | | | Show the value as an alert when its state matches any of these, LCARdS's state keys: an exact state (`on`), `above:N`, `below:N`, `at_least:N`, `at_most:N`, `between:A:B`, `between_exclusive:A:B`, `zero`, `non_zero`, `active`, `inactive` or `unavailable`. |
<!-- end generated -->

## How values show

- **Words for states.** `states` maps raw states to display text. With
  `float_precision` as well, a mapped state shows its word and any other
  value is formatted as a number.
- **On/off cells** (motion, doors, a switch shown read-only) are colored
  like a toggle, gold when on and gray when off, rather than by their
  position in the pillbox.
- **Alerts** show the value in blinking red. Use them sparingly: a dashboard
  that always blinks alerts no one.
- **Missing or unavailable** values show as `----`.

## Alerts

`alert` lists the states that make a cell an alert, in LCARdS's state keys,
the keys of its state maps. Any one that matches is enough:

```yaml
items:
  - { entity: binary_sensor.leak, name: Leak, alert: [on] }
  - { entity: sensor.cpu_temp, name: CPU, unit: "°C", alert: ["at_least:80"] }
  - { entity: sensor.battery, name: Battery, unit: "%", alert: ["below:15", unavailable] }
```

| Key | Matches |
|---|---|
| `on`, `open`, `heat` … | exactly that state |
| `above:N`, `below:N`, `at_least:N`, `at_most:N` | a number past N |
| `between:A:B` | a number from A to B; `between_exclusive:A:B` leaves out A and B |
| `zero`, `non_zero` | 0, or any other number |
| `active`, `inactive` | LCARdS's active states (`on`, `open`, `locked`, `heat`, `playing` …), or any other |
| `unavailable` | `unavailable` or `unknown` |

Quote a key with a colon in a flow list: `["at_least:80"]`. An item's
`alert` replaces its presets'.

## Meter and readout colors

A meter's segments and a readout's value take their colors from the value,
low to high: by default the theme's level colors, spread from `min` to `max`.
`segments` sets them as Home Assistant's gauge card does: each color from
its `from` value up to the next one's.

```yaml
items:
  - entity: sensor.cpu_usage
    name: CPU
    max: 100
    segments:
      - { from: 0, color: green }
      - { from: 60, color: gold }
      - { from: 85, color: red }
```

A meter's number of segments is `segment_count`.

In mock mode (`MOCK=true`), an entity shown on a bar, meter or readout gets
values inside that item's `min`–`max`, so fills sit partway and move.
