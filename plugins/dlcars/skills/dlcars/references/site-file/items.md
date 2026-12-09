<!-- Copied from docs/site-file/items.md by tools/sitedocs; edit that file, not this one. -->

# Items

An item is one live readout: an entity, and how to show it.

```yaml
items:
  - { entity: sensor.uplink, label: Uplink, max: 500, unit: " Mb/s", decimals: 1, color: violet-creme }
  - { entity: binary_sensor.door, label: Door, preset: [opened, alert_on] }
```

Every item names an `entity`. Which other settings apply depends on the
[section](sections.md) kind; a setting written on an item that its kind
doesn't use is an error. A chart has `sources` instead, in LCARdS's words
([Charts](charts.md#sources)).

<!-- generated: items -->
| Setting | cells | cascade | bars | meters | readouts | Meaning |
|---|---|---|---|---|---|---|
| `entity` | ✓ | ✓ | ✓ | ✓ | ✓ | The Home Assistant entity id, like `sensor.outside_temp`. |
| `preset` | ✓ | ✓ | ✓ | ✓ | ✓ | One [preset](presets.md) name, or a list applied in order. |
| `label` | ✓ | | ✓ | ✓ | ✓ | The caption. |
| `unit` | ✓ | ✓ | ✓ | ✓ | ✓ | Appended to the value; write `" ms"` for a space. |
| `decimals` | ✓ | ✓ | ✓ | ✓ | ✓ | Decimal places, 0–6. On cells, unset shows the raw state. |
| `min` | | | | ✓ | ✓ | The bottom of the scale; default 0. |
| `max` | | | ✓ | ✓ | ✓ | The top of the scale. Required (directly or from a preset) on bars, meters and readouts. |
| `segments` | | | | ✓ | | Meter segments, 2–64; default 16. |
| `color` | | | ✓ | | | The bar's [colour](colours.md). |
| `stops` | | | | ✓ | ✓ | [Colours](colours.md) from low to high; default the theme's level colours. |
| `states` | ✓ | ✓ | | | | Display words for states: `{ on: OPEN, off: CLOSED }`. |
| `alert_states` | ✓ | ✓ | | | | States shown as an alert: `[on]`. |
| `alert_at` | ✓ | ✓ | | | | Alert when the value is at or above this. |
| `alert_below` | ✓ | ✓ | | | | Alert when the value is below this. |
<!-- end generated -->

## How values show

- **Words for states.** `states` maps raw states to display text. With
  `decimals` as well, a mapped state shows its word and any other value is
  formatted as a number.
- **On/off cells** (motion, doors, a switch shown read-only) are coloured
  like a toggle, gold when on and grey when off, rather than by their
  position in the pillbox.
- **Alerts** show the value in blinking red. Use them sparingly: a dashboard
  that always blinks alerts no one.
- **Missing or unavailable** values show as `----`.

In mock mode (`MOCK=true`), an entity shown on a bar, meter or readout gets
values inside that item's `min`–`max`, so fills sit partway and move.
