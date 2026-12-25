<!-- Copied from docs/site-file/sliders.md by tools/sitedocs; edit that file, not this one. -->

# Sliders

A `slider` section is the [LCARdS](https://github.com/snootched/LCARdS)
slider card: the same settings, the same presets and the same drawing.
LCARdS's own slider code draws it on the server, at the size of its place on
the console, so a slider runs on the same old browsers as every other section
([decision 0017](https://github.com/adejong5/dlcars/blob/main/decisions/0017-lcards-sliders-in-quickjs.md)). A
slider from an LCARdS dashboard pastes into a section, and LCARdS's
[slider documentation](https://lcards.unimatrix01.ca/cards/slider-card/)
applies; [How sliders compare with LCARdS](#how-sliders-compare-with-lcards)
lists what Duotronic LCARS leaves out.

![Sliders in mock mode: a light's brightness as pills, a cover's position as a gauge, a fan's speed as a shaped slider, a light as a ring, and a media player's volume as a Picard column](https://github.com/adejong5/dlcars/blob/main/docs/img/sliders.webp)

```yaml
- heading: Bridge lights
  type: slider
  entity: light.bridge
  preset: pills-left-border
  text: { state: { show: true } }
- heading: Ready room
  type: slider
  entity: light.ready_room
  preset: ring
- heading: Shuttle bay
  type: slider
  entity: cover.shuttle_bay
  preset: gauge-left-border-rounded
  style:
    gauge:
      scale:
        tick_marks:
          major: { interval: 25 }
```

A slider shows one entity's value and sets it: a light's brightness, a
cover's position, a fan's speed, a climate's or water heater's temperature, a
media player's volume, a humidifier's humidity, a valve's position, an
`input_number` or a `number`. Drag it, or touch where the value should be.
LCARdS works out the service call, and Duotronic LCARS makes it: a light set to 20 %
gets `light.turn_on` with `brightness: 51`. Every slider for that entity, on
every console, then redraws with the new value.

A light follows the slider while it is dragged, at most five times a second;
anything else is set when the slider is let go. `control: { live_update }`
changes that. A sensor's slider, or one with `control: { locked: true }`, only
shows the value.

A slider fills its column's width. It is `5rem` high, a ring `14rem` and an
upright slider `18rem`; `height` changes it: a number is pixels, as in LCARdS
(`height: 120`), or write a length in `px`, `rem`, `em` or `vh`.

## Presets

`preset` picks LCARdS's look. `style` and `text` change any part of it.

| `preset` | Looks like |
|---|---|
| `pills-basic` | A row of pills, lit up to the value, colored along a gradient. |
| `pills-left-border` | The pills behind an LCARS left border, which holds the text. |
| `pills-left-border-rounded` | The same, its free end rounded. |
| `gauge-basic` | A ruler: ticks and labels, filled up to the value. |
| `gauge-left-border` | The ruler behind a left border. |
| `gauge-left-border-rounded` | The same, its free end rounded. |
| `shaped-horizontal` | A shape filled up to the value, its text beside it; `style.shaped.type` picks the shape (lozenge, rounded, diamond …). |
| `shaped-vertical` | The same, upright. |
| `ring` | A 270° arc around a large value; drag around the ring. |
| `picard-ring` | A thick, nearly full ring with flat ends, a small label over a large value. |
| `picard-gauge-vertical` | A Picard-era upright slider, framed in brackets. |
| `picard-gauge-column` | A Picard Titan column: numbers at both ends, a thin value bar, a range strip and ticks. |

A preset names its drawing, its `component`; without a preset, `component`
picks one: `default`, `picard`, `shaped`, `ring` or `demo`.

LCARdS's presets hide the entity's name and value: show them with
`text: { name: { show: true }, state: { show: true } }`.

## Settings

<!-- generated: slider-section -->
| Setting | Required | Meaning |
|---|---|---|
| `entity` | yes | The entity it shows and sets: a light's brightness, a cover's position, a fan's speed, a climate's or water heater's temperature, a media player's volume, a humidifier's humidity, a valve's position, an `input_number` or a `number`. Any other number, a sensor's say, it only shows. Or a [template](templates.md#an-entity-written-as-a-template) that names one. |
| `preset` |  | LCARdS's look for it: `pills-basic`, `pills-left-border`, `pills-left-border-rounded`, `gauge-basic`, `gauge-left-border`, `gauge-left-border-rounded`, `shaped-horizontal`, `shaped-vertical`, `ring`, `picard-ring`, `picard-gauge-vertical`, `picard-gauge-column` ([Presets](sliders.md#presets)). |
| `component` |  | The drawing, when no preset sets it: `default`, `picard`, `demo`, `shaped`, `ring`; default `default`. |
| `height` |  | The slider's height: a number of pixels, or a length in `px`, `rem`, `em` or `vh`; default `5rem`, `3rem` for a row of pills, `14rem` for a ring and `18rem` for an upright slider. A [template](templates.md#layout-settings) reloads the pages it lays out: use one sparingly. |
| `refresh` |  | The shortest gap between the slider's redraws as its entity, or one its settings read, changes: `1s`, `30s`; any time more than nothing, up to `1d`; default none, a redraw for each change. The latest change shows once the gap ends; dragging the slider draws it as often as before. A [template](templates.md#where-they-go) takes effect at the next redraw. |
| `width` |  | The slider's width, in the same units as `height`; default its column's, or `8rem` for an upright slider. It never grows past its column. A [template](templates.md#layout-settings) reloads the pages it lays out: use one sparingly. |
| `control` |  | What it sets and how: [below](#control). |
| `style` |  | LCARdS's slider style, as its card takes it: the track, pills, gauge, ring, borders, colors, ranges and markers. Duotronic LCARS passes it to LCARdS, which checks it. A marker or band can follow another entity: [Markers that follow other entities](sliders.md#markers-that-follow-other-entities). Its Jinja2 is rendered by Home Assistant ([Templates](templates.md#templates-in-drawings)). |
| `text` |  | LCARdS's text fields: the name and value labels, where they go and how they look, and fields of your own. Its Jinja2 is rendered by Home Assistant ([Templates](templates.md#templates-in-drawings)). |
| `ranges_attribute` |  | The attribute LCARdS compares with a style's `above`, `below` and `between` ranges; default the state. `brightness_pct` is a light's brightness, 0–100. |
| `state_attribute` |  | The attribute whose value picks a style's state color, before the state. |
<!-- end generated -->

### Control

<!-- generated: slider-control -->
| Setting | Required | Meaning |
|---|---|---|
| `min` |  | The low end; default the attribute's (0 for a percentage). May be a template. |
| `max` |  | The high end; default the attribute's (100 for a percentage). May be a template. |
| `step` |  | The step between values; default the attribute's. May be a template. |
| `attribute` |  | The attribute it shows and sets; default the domain's: a light's `brightness`, a cover's `current_position` … Also settable: a light's `color_temp_kelvin`, a cover's `current_tilt_position`, a climate's `target_temp_low`, `target_temp_high` and `humidity`. Any other attribute is shown, not set. |
| `locked` |  | `true`: it only shows the value. Default `false` when it can set its attribute. May be a template. |
| `live_update` |  | The entity follows the slider while it is dragged, at most five times a second, not only when it is let go. Default `true` for a light, `false` for anything else. |
| `invert_value` |  | `true` swaps the ends: the slider's low end sets the high value. |
<!-- end generated -->

## Markers that follow other entities

A marker or band in `style.ranges`, a range's `label.text` and any `text`
field can show another entity's state or attribute with LCARdS's
`{states.domain.object_id.state}` token (or `.attributes.name`), or
`states['domain.object_id']` in a `[[[ … ]]]` template. The slider is drawn
with those entities' states, and redrawn when what it reads of them
changes: a token's state or attribute, or for a template the whole entity:

```yaml
- heading: Main bridge
  type: slider
  entity: sensor.demo_temperature
  preset: gauge-left-border
  control: { min: 50, max: 90 }
  style:
    ranges:
      - min: "{states.input_number.demo_low.state}"     # a band between two helpers
        max: "{states.input_number.demo_high.state}"
        color: var(--lcards-green)
      - value: "{states.sensor.demo_temperature_24h_mean.state}"   # a marker at the day's mean
        color: var(--lcards-orange)
        label: { text: "AVG {states.sensor.demo_temperature_24h_mean.state}" }
```

A template can also build the id in code (`states['sensor.' + room]`): the
first time the slider is drawn, it notes the entities it asked for and
wasn't given, and is drawn again with them, noting what it reads of each:
the state, the attributes it names, or all of it when it lists them (or
names more than 32). From then on it is drawn with that and redrawn when
that changes, until a drawing no longer asks for the entity (the id it
builds has changed) or the site file reloads. A slider follows at most 32
entities this way.

A marker whose entity Home Assistant doesn't have, or whose state isn't a
number, isn't drawn. `dlcars check` names an entity Home Assistant doesn't
have when its id is written out; it can't see an id a template builds. In
mock mode, each entity a slider names or asks for gets a value between its
`control` `min` and `max`.

## How sliders compare with LCARdS

LCARdS's own slider code draws Duotronic LCARS's sliders, at the release
`tools/lcardsslider` pins, so the presets, settings, defaults, colors,
drawing and service calls are LCARdS's. A slider section takes the part of
the LCARdS slider card that suits a wall console:

- **No animation.** Each drawing is a still; the value jumps to its new
  place, where LCARdS slides it there.
- **The value text follows Home Assistant.** While a slider is dragged its
  fill follows the finger at once, and its text the entity's state as Home
  Assistant reports it back, a moment later. LCARdS does the same.
- **Templates run on the server.** A `[[[ … ]]]` template or a token in
  `text` or `style` sees the slider's own entity and the entities it names
  ([Markers that follow other entities](#markers-that-follow-other-entities)),
  not every entity in Home Assistant. Jinja2 is rendered by Home
  Assistant, and its result put in its place before the slider is drawn
  ([Templates in drawings](templates.md#templates-in-drawings)).
  A template has 10 seconds and 64 MB: a template that runs away shows nothing, and
  doesn't slow the server.
- **Colors are the theme's.** The color names LCARdS reads are the theme's
  ([Themes](https://lcars.duotronic.dev/design/themes#writing-a-theme)).
- **No actions, rules or data sources**: `tap_action`, `hold_action`,
  `rules`, `data_sources`, `animations` and `sounds` need LCARdS running in
  the browser. Give the page a [control](controls.md) for an action.
