<!-- Copied from docs/site-file/controls.md by tools/sitedocs; edit that file, not this one. -->

# Controls

A control is a button bound to an entity. Controls are defined once under
`controls:`, keyed by an id, and placed by id: in a page's `controls` (the
quick-action buttons under the banner) or in a `controls` section's `groups`
(pill toggles in a bezel).

```yaml
controls:
  porch: { name: Porch, entity: light.porch }   # a press toggles it
  front_door: { name: Front Door, entity: lock.front_door }
  evening:
    name: Evening
    entity: scene.evening
    tap_action:
      action: perform-action
      perform_action: scene.turn_on
      target: { entity_id: scene.evening }
```

The settings are Home Assistant's and LCARdS's: a button card's `name`,
`entity` and `tap_action`, and LCARdS's `state_classification`.

<!-- generated: controls -->
| Setting | Required | Meaning |
|---|---|---|
| (the id) | yes | Lower-case letters, digits and `_`. |
| `name` | yes | The button text, as in Home Assistant and LCARdS. |
| `entity` | yes | The entity whose state lights it, and that a toggle acts on. |
| `tap_action` |  | What a press does, as Home Assistant's and LCARdS's `tap_action`: `toggle` (the default), `perform-action` or `none` ([Pressing](#pressing)). |
| `state_classification` |  | When it is lit, as LCARdS's: `{ active, inactive, else }` ([Lit or not](#lit-or-not)). |
<!-- end generated -->

## Pressing

`tap_action` is what a press does, as in a Home Assistant or LCARdS card:

| `action` | A press |
|---|---|
| `toggle` (the default) | Toggles the entity as Home Assistant's toggle does: a lock that is `locked` unlocks and any other locks, a cover or valve that is `closed` opens and any other closes, a button is pressed, a scene turned on, anything else turned on from `off` and off from any other state. |
| `perform-action` | Runs `perform_action` (`light.turn_on`) with its `data` and `target`, whatever the state. Home Assistant's older `call-service`, `service` and `service_data` work too. |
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
    state_classification: { inactive: [locked], else: active }
```

A climate entity in `heat_cool` is not active by LCARdS's list:
`state_classification: { active: [heat_cool] }` lights it.

## Which entities

Controls are for entities with a service that changes them: switches,
lights, locks, fans, input booleans, climate on/off. A read-only entity
belongs in a section's [items](items.md), never on a toggle. See
[Designing dashboards](../design/dashboards.md#choosing-a-component-from-the-entity).

Only Duotronic LCARS's own pages can press a control: the server rejects requests
from other sites, so controls need JavaScript.
