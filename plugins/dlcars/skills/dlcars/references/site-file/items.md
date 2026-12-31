<!-- Copied from docs/site-file/items.md by tools/sitedocs; edit that file, not this one. -->

# Items

An item is one live readout: an entity, and how to show it.

```yaml
items:
  - { entity: sensor.uplink, name: Uplink, max: 500, unit: " Mb/s", float_precision: 1, color: violet-creme }
  - { entity: binary_sensor.door, name: Door, preset: [opened, blink_on] }
```

Every item names an `entity`. Which other settings apply depends on the
[section](sections.md) type; a setting written on an item that its type
doesn't use is an error. A chart has `sources` instead, in LCARdS's words
([Charts](charts.md#sources)).

<!-- generated: items -->
| Setting | cells | cascade | bars | meters | readouts | Meaning |
|---|---|---|---|---|---|---|
| `entity` | ✓ | ✓ | ✓ | ✓ | ✓ | The Home Assistant entity id, like `sensor.outside_temp`, or a [template](templates.md#an-entity-written-as-a-template) that names one. |
| `preset` | ✓ | ✓ | ✓ | ✓ | ✓ | One [preset](presets.md) name, or a list applied in order. |
| `name` | ✓ | | ✓ | ✓ | ✓ | The caption, as in Home Assistant and LCARdS. |
| `short_name` | ✓ | | ✓ | ✓ | ✓ | A short form shown in place of the name whenever it is set, for a name too long for its place; screen readers still get the name, or without one the entity's friendly name ([Short names](controls.md#short-names)). |
| `unit` | ✓ | ✓ | ✓ | ✓ | ✓ | Appended to the value; write `" ms"` for a space. |
| `float_precision` | ✓ | ✓ | ✓ | ✓ | ✓ | Decimal places, 0–6, as LCARdS's chart sources take them. On cells, unset shows the raw state. |
| `min` | | | | ✓ | ✓ | The bottom of the scale; default 0. |
| `max` | | | ✓ | ✓ | ✓ | The top of the scale. Required (directly or from a preset) on bars and meters; on a readout, it colors a number ([Readouts of any state](#readouts-of-any-state)). |
| `segment_count` | | | | ✓ | | Meter segments, 2–64; default 16. |
| `segments` | | | | ✓ | ✓ | Colors by value, as Home Assistant's gauge card takes them: a list of `{ from, color }`, each [color](colors.md) from its value up to the next one's; default the theme's level colors, spread from `min` to `max`. |
| `color` | | | ✓ | | | The bar's [color](colors.md). |
| `states` | ✓ | ✓ | | | ✓ | Display words for states, written in their own case and drawn in capitals: `{ on: Open, off: Closed }`. |
| `animations` | ✓ | ✓ | | | | LCARdS's [animations](items.md#animations), each played while its condition holds: `[{ trigger: on_entity_change, preset: blink, while: { state: "on" } }]`. They move the value; its colors stay. |
| `rounded` | ✓ | | | | | Which ends of its pill are rounded: `both`, `none`, `left` or `right`. Default: an end beside another pill in its row is square, the others are rounded or square at random, and a pill alone is rounded at both ([Pill corners](sections.md#pill-corners)). |
<!-- end generated -->

Most of an item's settings may be [templates](templates.md), whose
results show in their place: `max: "{states.climate.bridge.attributes.temperature}"`.

A `name` too long for its cell, bar, meter or readout can have a
`short_name` the console shows in its place, while screen readers still
read the name ([Short names](controls.md#short-names)).

## How values show

- **Words for states.** `states` maps raw states to display text. With
  `float_precision` as well, a mapped state shows its word and any other
  value is formatted as a number.
- **On/off cells** (motion, doors, a switch shown read-only) are colored
  like a toggle, gold when on and gray when off, rather than by their
  position in the pillbox.
- **Animations** move the value while a condition holds; its colors stay.
  Use them sparingly: a dashboard that always blinks draws no one's eye.
- **Missing or unavailable** values show as `----`, with their unit
  (`---- Mb/s`). A cell, or a readout's value and chip, then takes the
  theme's unavailable colors, as a control does.

## Animations

`animations` on a cell or cascade item are LCARdS's card animations, in its
words: a `preset`, and with `trigger: on_entity_change`, a `while`
condition on the item's entity that it plays as long as it holds. They
move the value and leave its colors alone, so a lit cell stays lit.

```yaml
items:
  - entity: binary_sensor.leak
    name: Leak
    animations:
      - { trigger: on_entity_change, preset: strobe, while: { state: "on" }, essential_motion: true }
  - entity: sensor.cpu_temp
    name: CPU
    unit: "°C"
    animations:
      - { trigger: on_entity_change, preset: pulse, while: { at_least: 80 } }
  - entity: sensor.battery
    name: Battery
    unit: "%"
    animations:
      - { trigger: on_entity_change, preset: blink, while: { below: 15 } }
      - { trigger: on_entity_change, preset: blink, while: { state: unavailable } }
```

- **The presets** are LCARdS's, with its default look and timing: `blink`
  fades to 30% and back, `strobe` flashes to nothing and back, and `pulse`
  grows a little and brightens. The page draws them in CSS, so old
  consoles play them; LCARdS's other presets play only in its browser
  code.
- **`trigger: on_load`**, the default, plays it always. **`on_entity_change`**
  with `while` plays it while the condition holds and stops it when it
  doesn't. A page redraws a value whenever it changes, so an animation that
  plays once on a change can't be told apart from a redraw: `from_state`,
  `to_state` and a `loop` count aren't taken.
- **Several entries:** the first whose condition holds plays.
- **Reduced motion:** a console set to reduce motion stills them, as LCARdS
  does, except one with `essential_motion: true`. Keep that for motion that
  carries meaning.
- An item's `animations` replace its presets'.

<!-- generated: animation -->
| Setting | Required | Meaning |
|---|---|---|
| `preset` | yes | What it does, as LCARdS's preset of the name: `blink` (fades to 30% and back, 1.2 s each way), `strobe` (to nothing and back, 0.1 s each way) or `pulse` (grows a little and brightens, 1.2 s each way). |
| `trigger` |  | When it plays: `on_load` (the default) always; `on_entity_change` while `while` holds. |
| `while` |  | With `on_entity_change`: the condition on the item's entity it plays while ([Animations](items.md#animations)), or a [template](templates.md) that gives true or false. |
| `duration` |  | Milliseconds each way; default the preset's. |
| `loop` |  | `true`, LCARdS's default: it loops while it plays. |
| `essential_motion` |  | `true` plays it even on a device set to reduce motion, which otherwise stills it, as in LCARdS. Only for motion that carries meaning. |
| `entity` |  | The entity it watches: the item's own, the default. |
| `enabled` |  | `false` keeps the entry but never plays it. |
| `id` |  | A name for the entry. |
<!-- end generated -->

`while` takes one condition, LCARdS's: `state` or `not_state` alone, or
number bounds, which combine (`at_least: 20` with `at_most: 80` is a
range). A state that isn't a number fails every bound. Quote `"on"` and
`"off"` to keep them text in other YAML tools.

<!-- generated: animation-while -->
| Setting | Required | Meaning |
|---|---|---|
| `state` |  | Play while the state is this text (`"on"`, `unavailable`). |
| `not_state` |  | Play while the state is anything but this text. |
| `above` |  | Play while the value is more than this. |
| `at_least` |  | Play while the value is this or more. |
| `below` |  | Play while the value is less than this. |
| `at_most` |  | Play while the value is this or less. |
<!-- end generated -->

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

## Readouts of any state

A readout shows any state, not only a number: a motion sensor, a door, a
person's zone. Leave out `max` and `segments`, and `states` gives the
words, as on cells (the `motion` and `opened` [presets](presets.md) set
them):

```yaml
- heading: Motion
  type: readouts
  items:
    - { entity: binary_sensor.deck_motion, name: Deck 2, preset: motion }   # MOTION or CLEAR
    - { entity: person.demo, name: Captain }                                # home
```

A state without a word shows as Home Assistant has it, its underscores as
spaces: `not_home` is NOT HOME. `on` and `off` show in the theme's on and
off colors, as a control's button does, and any other state in the
section's `color`. A number shows
in the section's color too, until `max` or `segments` color it by value;
`dlcars check` warns about a readout with them on an entity that isn't a
number. Unknown and unavailable show `----`.

In mock mode (`MOCK=true`), an entity shown on a bar, meter or readout gets
values inside that item's `min`–`max`, so fills sit partway and move.
