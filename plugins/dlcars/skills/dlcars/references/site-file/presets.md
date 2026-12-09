<!-- Copied from docs/site-file/presets.md by tools/sitedocs; edit that file, not this one. -->

# Presets

A preset is a named set of [item](items.md) settings. An item uses one or
more with `preset:` (a name or a list); presets apply in order and the item's
own settings win.

```yaml
items:
  - { entity: sensor.kitchen_temp, label: Kitchen, preset: room_temp_f }
  - { entity: binary_sensor.door, label: Door, preset: [opened, alert_on] }
  - { entity: sensor.attic_temp, label: Attic, preset: room_temp_f, max: 120 }  # override
```

Settings a preset makes that the section kind doesn't use are ignored, so
`percent` works on a bar or a meter.

## Built-in presets

<!-- generated: presets -->
| Preset | Settings |
|---|---|
| `room_temp_f` | `min: 50, max: 90, unit: "°F", decimals: 1, segments: 16` |
| `room_temp_c` | `min: 10, max: 32, unit: "°C", decimals: 1, segments: 16` |
| `percent` | `min: 0, max: 100, unit: "%", decimals: 0, segments: 16` |
| `battery` | `max: 100, unit: "%", decimals: 0, color: ice` |
| `opened` | `states: { on: OPEN, off: CLOSED }` |
| `motion` | `states: { on: MOTION, off: CLEAR }` |
| `update` | `states: { on: AVAILABLE, off: CURRENT }` |
| `alert_on` | `alert_states: [on]` |
<!-- end generated -->

## Your own

Define presets under `presets:` at the top level, with any name that isn't a
built-in. A preset holds item settings only (no `entity` or `preset`).

```yaml
presets:
  hot_cpu: { alert_at: 160 }
  busy:    { alert_at: 85 }

# … later, in a section:
items:
  - { entity: sensor.cpu_temp, unit: "°F", decimals: 0, preset: hot_cpu }
```
