<!-- Copied from docs/site-file/controls.md by tools/sitedocs; edit that file, not this one. -->

# Controls

A control is a button bound to an entity. Controls are defined once under
`controls:`, keyed by an id, and placed by id: in a page's `quick_actions` (the
buttons under the banner), in a `controls` section's `groups`
(pill toggles in a bezel), or as a panel's button.

```yaml
controls:
  porch: { name: Porch, entity: light.porch }   # a press toggles it
  front_door:                                   # a press asks first: UNLOCK FRONT DOOR
    name: Front Door
    entity: lock.front_door
    tap_action: { action: toggle, confirmation: true }
  evening:
    name: Evening
    entity: scene.evening
    tap_action:
      action: perform-action
      perform_action: scene.turn_on
      target: { entity_id: scene.evening }
```

The settings are Home Assistant's and LCARdS's: a button card's `name`,
`entity`, `tap_action`, `show_name` and `show_state`, a tile card's
`state_content`, and LCARdS's `state_classification`.

<!-- generated: controls -->
| Setting | Required | Meaning |
|---|---|---|
| (the id) | yes | Lower-case letters, digits and `_`. |
| `name` | yes | The button text, as in Home Assistant and LCARdS. |
| `short_name` |  | A short form the button shows in place of the name whenever it is set, for a name too long for it; screen readers still get the name ([Short names](#short-names)). |
| `entity` | yes | The entity whose state lights it, and that a toggle acts on; or a [template](templates.md#an-entity-written-as-a-template) that names one. |
| `tap_action` |  | What a press does, as Home Assistant's and LCARdS's `tap_action`: `toggle` (the default), `perform-action` or `none` ([Pressing](#pressing)). A `perform-action`'s settings may be [templates](#templates-in-an-action). `confirmation` asks before it acts ([Asking first](#asking-first)). |
| `state_classification` |  | When it is lit, as LCARdS's: `{ active, inactive, else }` ([Lit or not](#lit-or-not)); or `{ active: … }`, a [template](templates.md) that gives true or false. |
| `show_name` |  | `false` hides the name, as Home Assistant's button card; default `true` ([What a button shows](#what-a-button-shows)). |
| `show_state` |  | `true` shows the state after the name, as Home Assistant's button card; default `false`, or `true` with `state_content`. |
| `state_content` |  | What the state shows, as Home Assistant's tile card: `state` (ON or OFF) or an attribute's name, such as `brightness`, or a list of them; default `state`. |
| `color` |  | Its [color](colors.md) when lit, as Home Assistant's tile card's `color`; or its colors in each state, as LCARdS's state map: `{ active: red, inactive: gray, unavailable: black }`. Default the theme's ([Colors](#colors)). |
| `text_color` |  | Its text [color](colors.md): one color for every state, or `{ active, inactive, unavailable }`, as LCARdS's. Default the theme's. |
<!-- end generated -->

## What a button shows

A control's button shows its name, and its color says whether it is lit
([Lit or not](#lit-or-not)). As on Home Assistant's button card,
`show_state: true` adds its state after the name, `PORCH · ON`, and
`show_name: false` hides the name. With both hidden, the button shows only
its color; screen readers still hear its name, which is also its tooltip.

`state_content`, as on Home Assistant's tile card, says what the state
shows: `state`, ON or OFF as the button is lit, or an attribute's value, or
a list of them joined with ` · `. A light's `brightness` shows in percent.
An attribute the entity doesn't have is left out, and with none of them,
the button shows ON or OFF. Setting `state_content` shows the state, unless
`show_state: false` says not.

```yaml
controls:
  porch: { name: Porch, entity: light.porch }                       # PORCH
  bridge: { name: Bridge, entity: light.bridge, show_state: true }  # BRIDGE · ON
  ready_room: { name: Ready Room, entity: light.ready_room, state_content: brightness }  # READY ROOM · 60%
  hall: { name: Hall, entity: light.hall, show_name: false }        # its color only
```

These settings are the control's, wherever it is placed. A place can show
it otherwise: a panel button takes them beside `control`, and in a page's
`quick_actions` or a section's `groups`, a control id can be a mapping:

```yaml
panels:
  - buttons:
      - { control: bridge, show_state: false }   # BRIDGE in the narrow panel
pages:
  - path: ops
    title: Operations
    quick_actions: [porch, { control: ready_room, show_name: false }]   # 60%
```

In a `controls` section's group, a place also takes `rounded`, for which
ends of its pill are rounded ([Pill corners](sections.md#pill-corners)).

## Short names

Write every `name` in its normal case, `Main Engineering Lights`: the
console draws names in capitals, and screen readers read the name as it is
written. A name that doesn't fit its button, pill or readout can have a
`short_name`, which the console shows in its place whenever it is set,
wide or narrow; screen readers, and everything else that names the thing,
still use `name`.

```yaml
controls:
  eng_lights:
    name: Main Engineering Lights   # what screen readers say
    short_name: ENG LTS             # what the button shows
    entity: light.engineering
```

A button or a page link with a short name tells screen readers both, the
name and then what it shows (`Main Engineering Lights, ENG LTS`), so
someone using voice control can say the words they see. `short_name` works
the same on a sidebar's or panel's buttons ([Panels](pages.md#panels)) and
on items ([Items](items.md)), and a preset may set it. Without `name`, the
default name is the full one: a page link's page title, or an entity's
friendly name. An empty `short_name` is an error.

## Pressing

`tap_action` is what a press does, as in a Home Assistant or LCARdS card:

| `action` | A press |
|---|---|
| `toggle` (the default) | Toggles the entity as Home Assistant's toggle does: a lock that is `locked` unlocks and any other locks, a cover or valve that is `closed` opens and any other closes, a button is pressed, a scene turned on, anything else turned on from `off` and off from any other state. |
| `perform-action` | Runs `perform_action` (`light.turn_on`) with its `data` and `target`, whatever the state. |
| `none` | Nothing: the button only shows the state. |

```yaml
controls:
  movie:
    name: Movie
    entity: light.lounge
    tap_action:
      action: perform-action
      perform_action: light.turn_on
      data: { brightness_pct: 20 }
      target: { entity_id: light.lounge }
```

A console can't open Home Assistant's dialogs, so `more-info`, `assist`,
`url` and `fire-dom-event` are errors, as are `hold_action` and
`double_tap_action`. A page link is a [panel](pages.md#panels) button.

### Asking first

An action that is hard to undo, or that matters for safety, can ask before
it runs, with Home Assistant's `confirmation`: a press shows the question
over the page, with two buttons of one size, CANCEL and one that says what
it will do (UNLOCK FRONT DOOR). Only that one acts; CANCEL, a tap beside
the question or Escape leaves things as they are.

```yaml
controls:
  front_door:
    name: Front Door
    entity: lock.front_door
    tap_action:
      action: toggle
      confirmation: true             # asks "Unlock Front Door?" while it's locked
  garage:
    name: Garage
    entity: cover.garage_door
    tap_action:
      action: perform-action
      perform_action: cover.open_cover
      target: { entity_id: cover.garage_door }
      confirmation:
        text: "Open the garage to the street?"
        exemptions:
          - user: 0123456789abcdef0123456789abcdef   # a Home Assistant user's id
```

- **The button names the call the press would make, and the control:** a
  toggle's is worked out at the press, so a locked door's says UNLOCK
  FRONT DOOR and an unlocked one's LOCK FRONT DOOR. `turn_on` is TURN ON,
  `open_cover` OPEN, `press` PRESS; another action is its name in words
  (`set_temperature`: SET TEMPERATURE).
- **The answer does what the button said, or asks again:** if the press
  would make another call by the time it's answered (the door was locked
  from elsewhere, or a template's result changed), nothing happens and
  the question comes back, naming the new call.
- **`text`** is the question; without it, the question is the button's
  words (Unlock Front Door?). Quote a question that ends in `?`.
- **`exemptions`** are the Home Assistant users not asked: a console that
  stands for one of them (its **User** on the Consoles tab,
  [Connecting consoles](https://lcars.duotronic.dev/getting-started/consoles#pairing)) acts at
  once. A browser that isn't a paired console stands for no one, and is
  always asked. A user's id is under Settings → People → Users, with
  advanced mode on.
- The server decides: it acts only on a press that carries the answer,
  and answers any other with the question.
- A control whose action is `none` has nothing to ask about, and a
  [panel](pages.md#panels) button or a [picture](pictures.md) only opens a
  page: their `confirmation` is an error.

### Templates in an action

A `perform-action`'s `perform_action`, any value in its `data` and any id
in its `target` may be a [template](templates.md). They are worked out
when the button is pressed, with the states as they are then: a
thermostat a degree warmer than it is set,

```yaml
controls:
  warmer:
    name: Warmer
    entity: climate.bridge
    tap_action:
      action: perform-action
      perform_action: climate.set_temperature
      data:
        temperature: "{{ state_attr('climate.bridge', 'temperature') | float + 1 }}"
      target: { entity_id: climate.bridge }
```

A `data` result that reads as JSON is that value (`21.5` is a number);
a `target` result may be several ids, separated by commas or as a JSON
list. A result the action can't take (an action that isn't
`domain.action`, an id that isn't one) makes the press do nothing, and
the server's log says why. The server logs each call a templated action
makes: its action, its target and the names of its data's settings (their
values only at the debug level, since they may hold a code).

## Lit or not

A control is lit (gold) while its entity is active and dim otherwise, and
keeps up with changes made elsewhere (a wall switch, the Home Assistant app).
Active states are LCARdS's: `on`, `open`, `playing`, `home`, `heat`, `cool`,
`auto`, `fan_only`, `dry`, `locked`, the `armed_*` states, `cleaning`,
`mowing`, `docked`, `returning`, `paused`, `active` and `above_horizon`.
`unavailable` and `unknown` are never active.

`state_classification` changes that, as in LCARdS: `active` adds states,
`inactive` removes them, and `else` (`active` or `inactive`, by default
`inactive`) is every state neither names. A door lock lit while it's open:

```yaml
controls:
  front_door:
    name: Front Door
    entity: lock.front_door
    tap_action: { action: toggle, confirmation: true }
    state_classification: { inactive: [locked], else: active }
```

A climate entity in `heat_cool` is not active by LCARdS's list:
`state_classification: { active: [heat_cool] }` lights it.

`active` may instead be a [template](templates.md) that gives true or
false, and decides alone: a lamp lit while it is bright,

```yaml
    state_classification: { active: "[[[ return (entity.attributes.brightness || 0) > 128 ]]]" }
```

While the template has no result, LCARdS's active states decide.

A control's `name`, `color` and `text_color` may be templates too, and
so may its `entity`: a button for the light of the room an
`input_select` picks follows the room, and a press acts on the light its
button shows
([An entity written as a template](templates.md#an-entity-written-as-a-template)).

## Colors

A control's button takes the theme's colors: gold lit, gray not, and
darker still, with orange-red text, while its entity is `unavailable` or
`unknown` (as LCARdS draws it), when the button says UNAVAILABLE.
`color` gives it its own, in any of the [colors](colors.md) a site file
takes. One color is its color lit, as Home Assistant's tile card's `color`;
a mapping of `active`, `inactive` and `unavailable`, LCARdS's state map,
sets any of them. `text_color` does the same for its text, and there one
color is every state's, as LCARdS reads a plain color:

```yaml
controls:
  floods: { name: Floodlights, entity: light.floods, color: red }   # red lit, gray not
  motion:
    name: Motion
    entity: binary_sensor.deck_motion
    color: { active: mars, inactive: var(--lcars-gray), unavailable: black }
    text_color: { active: white, unavailable: red }
```

They apply wherever the control's button is placed, and a place can change
them as it can the other settings ([What a button shows](#what-a-button-shows)):
`{ control: floods, color: sunflower }`. A sidebar panel's page link or
label takes one `color` and one `text_color`. The text on a palette color,
unless `text_color` sets it, is black, or white where black doesn't reach a
contrast of 4.5:1. In an alert, a palette name or a theme variable changes
with the theme's other colors, and a hex value, a CSS color or a named
color such as `var(--lcars-red)` stays as it is, and the text on a palette
color turns black or white where it would no longer read
([How the pages change](alerts.md#how-the-pages-change)).

## Which entities

Controls are for entities with a service that changes them: switches,
lights, locks, fans, input booleans, climate on/off. A read-only entity
belongs in a section's [items](items.md), never on a toggle. See
[Designing dashboards](../design/dashboards.md#choosing-a-component-from-the-entity).

Only Duotronic LCARS's own pages can press a control: the server rejects requests
from other sites, so controls need JavaScript.
