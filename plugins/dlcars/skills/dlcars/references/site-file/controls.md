<!-- Copied from docs/site-file/controls.md by tools/sitedocs; edit that file, not this one. -->

# Controls

A control is a button bound to an entity. Controls are defined once under
`controls:`, keyed by an id, and placed by id: in a page's `controls` (the
quick-action buttons under the banner) or in a `controls` section's `groups`
(pill toggles in a bezel).

```yaml
controls:
  porch: { label: Porch, entity: light.porch }   # domain comes from the entity
  front_door:
    label: Front Door
    entity: lock.front_door
    on: unlock               # service for "turn on" (default turn_on)
    off: lock                # service for "turn off" (default turn_off)
    inactive_states: [locked]
```

<!-- generated: controls -->
| Setting | Required | Meaning |
|---|---|---|
| (the id) | yes | Lower-case letters, digits and `_`. |
| `label` | yes | The button text. |
| `entity` | yes | The entity it acts on. |
| `domain` |  | The service domain; default the entity's (`light` for `light.porch`). |
| `on` |  | The service that turns it on; default `turn_on`. |
| `off` |  | The service that turns it off; default `turn_off`. |
| `active_states` |  | The control is on only in these states. |
| `inactive_states` |  | The control is on except in these states (not with `active_states`). |
<!-- end generated -->

## On or off

A control shows lit (gold) when on and dim when off, and keeps up with
changes made elsewhere (a wall switch, the Home Assistant app). Pressing it
calls `off` if it is on, `on` if it is off.

By default a control is **on** unless its state is `off`, `unknown`,
`unavailable` or empty. Use `active_states` or `inactive_states` (not both)
when a domain's states differ. For a lock whose state may be `unknown`,
`inactive_states: [locked]` makes anything but `locked` count as on
(unlocked), so a press sends `lock` rather than wedging on the unknown
state.

## Which entities

Controls are for entities with a service that changes them: switches,
lights, locks, fans, input booleans, climate on/off. A read-only entity
belongs in a section's [items](items.md), never on a button. See
[Designing dashboards](../design/dashboards.md#choosing-a-component-from-the-entity).

Only Duotronic LCARS's own pages can press a control: the server rejects requests
from other sites, so controls need JavaScript.
