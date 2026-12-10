<!-- Copied from docs/site-file/presets.md by tools/sitedocs; edit that file, not this one. -->

# Presets

A preset is a named set of [item](items.md) settings. An item uses one or
more with `preset:` (a name or a list); presets apply in order and the item's
own settings win.

```yaml
items:
  - { entity: sensor.kitchen_temp, name: Kitchen, preset: room_temp_f }
  - { entity: binary_sensor.door, name: Door, preset: [opened, blink_on] }
  - { entity: sensor.attic_temp, name: Attic, preset: room_temp_f, max: 120 }  # override
```

Settings a preset makes that the section type doesn't use are ignored, so
`percent` works on a bar or a meter.

## Built-in presets

<!-- generated: presets -->
| Preset | Settings |
|---|---|
| `room_temp_f` | `min: 50, max: 90, unit: "°F", float_precision: 1, segment_count: 16` |
| `room_temp_c` | `min: 10, max: 32, unit: "°C", float_precision: 1, segment_count: 16` |
| `percent` | `min: 0, max: 100, unit: "%", float_precision: 0, segment_count: 16` |
| `battery` | `max: 100, unit: "%", float_precision: 0, color: ice` |
| `opened` | `states: { on: OPEN, off: CLOSED }` |
| `motion` | `states: { on: MOTION, off: CLEAR }` |
| `update` | `states: { on: AVAILABLE, off: CURRENT }` |
| `blink_on` | `animations: [{ trigger: on_entity_change, preset: blink, while: { state: "on" } }]` |
<!-- end generated -->

## Your own

Define presets under `presets:` at the top level, with any name that isn't a
built-in. A preset holds item settings only (no `entity` or `preset`).

```yaml
presets:
  hot_cpu: { animations: [{ trigger: on_entity_change, preset: blink, while: { at_least: 160 } }] }
  busy:    { animations: [{ trigger: on_entity_change, preset: pulse, while: { at_least: 85 } }] }

# … later, in a section:
items:
  - { entity: sensor.cpu_temp, unit: "°F", float_precision: 0, preset: hot_cpu }
```
