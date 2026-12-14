<!-- Copied from docs/site-file/templates.md by tools/sitedocs; edit that file, not this one. -->

# Templates

A setting written as a template shows the template's result in its place.
Templates run on the server, or in Home Assistant, never on a console:
the console gets the result as part of its page, and a new result
reaches it on the page's stream, as a new state does.

```yaml
items:
  - entity: sensor.demo_temperature
    name: "{{ state_attr('climate.bridge', 'friendly_name') }}"
    max: "[[[ return states['climate.bridge'].attributes.temperature + 5 ]]]"
    unit: " {entity.attributes.unit_of_measurement}"
```

## Three ways to write one

- **JavaScript**, as LCARdS's cards take it: the code between `[[[` and
  `]]]`, which `return`s the value. It reads `states['domain.object_id']`
  (each with `state`, `attributes`, `entity_id` and `last_updated`),
  `entity` (the setting's own entity, below), `hass.states`, and
  `variables`. It may build an id in code
  (`states['sensor.' + variables.room + '_temperature']`): it follows the
  entity it names each time it runs.
- **Tokens**, LCARdS's, in any text: `{states.domain.object_id.state}`,
  `{states.domain.object_id.attributes.name}`, `{entity.state}`,
  `{entity.attributes.name}`, `{variables.name}`. Each is the state or
  attribute as it is, with no formatting.
- **Jinja2**, Home Assistant's: text with `{{ … }}`, `{% … %}` or
  `{# … #}`. Home Assistant renders it, with all of its functions and
  filters (`states()`, `is_state()`, `state_attr()`, `area_entities()` …),
  and renders it again whenever what it reads changes, as it does for its
  own template entities. It is sent `variables`, and `entity` (the
  entity's id) and `config` where it names them, as LCARdS sends them.

A setting's **entity** is the item's, the control's, or the entity
button's; a theme and the alert overlay's texts have none.

## Where they go

| Where | Settings that may be templates |
|---|---|
| A page or the site ([Themes](pages.md#themes)) | `theme` |
| The alert overlay ([Alerts](alerts.md#the-overlay)) | `alert_text` and `sub_text` |
| An item in cells, bars, meters, readouts or a cascade ([Items](items.md)) | `name`, `unit`, `float_precision`, `min`, `max`, `segment_count`, `color`, each of `states`' words, each segment's `from` and `color`, each animation's `while` |
| A control ([Controls](controls.md)), or a control in a place | `name`; `color` and `text_color`, one color or each of `active`, `inactive` and `unavailable`; `state_classification: { active: … }` |
| An entity button ([Entity buttons](pages.md#entity-buttons)) | `name`, each of `states`' words, `color` and `text_color` |

A preset's template is the item's that takes it, unless the item writes
the setting itself. A place's own colors replace the control's, templates
included.

Other settings take no templates yet, among them an item's `entity`,
a chart's and a slider's settings (a slider's `style` and `text` take
JavaScript and tokens, which LCARdS's card runs: [Sliders](sliders.md)),
and actions. A template in a setting that takes none, such as a page's
title or a section's heading, is an error when the file loads, with the
line.

## What a result must be

Each setting checks its result as it checks the site file's value:

- **Text** (`name`, `unit`, states' words): any text.
- **A number** (`min`, `max`, a segment's `from`), or **a whole number**
  (`float_precision`, `segment_count`): its text, like `71.5` or `2`.
- **A color**: anything the site file takes as one
  ([Colors](colors.md)). A result that isn't a color never reaches a
  page.
- **True or false** (an animation's `while`, a control's `active`): `true`,
  `on`, `yes` or `1`, or `false`, `off`, `no`, `0` or nothing, as
  JavaScript and Jinja2 write them (`True` too).

Results that together make a setting the file couldn't load, such as a
`max` not above `min`, leave the item as the file gives it.

## Until there is a result, and when one fails

A page waits up to a second for its templates' first results (its own
items', every control's and entity button's, and the alert overlay's). A template
that has none yet shows the site file's value for its setting, or the
setting's default: an animation doesn't play, a control is lit as
LCARdS's active states say, a `max` with no value is one above `min`.

A template that fails (an error, a result its setting can't take) keeps
the last good value, and the Core shows why, with its line, until it
gives a good one. A Jinja2 template Home Assistant can't render, such as
any but `{{ states('…') }}` in mock mode, shows its text in a setting of
text. A JavaScript template gets 1 second; one that takes longer counts
as an error and isn't run again for a minute.

## When they run again

A template's result is computed once, however many pages and consoles
show it, and again only when it may change:

- when what it read of a state changes (its state, or an attribute it
  named: not every change of the entity);
- when an entity it asked for that Home Assistant didn't have comes;
- each minute, when it reads the clock (`new Date()`, `Date.now()`;
  `now()` in Jinja2);
- at most once a minute, when it lists every state
  (`Object.keys(states)`), as Home Assistant does with its own templates;
- when a variable it reads changes ([Variables](pages.md#variables)).

A new result redraws the elements that show it, and only when it differs
from the last. When a state changes, an element whose JavaScript or token
template reads it is sent once its template has run again, with the new
state and the new result together (within 2 seconds, however long the
template takes). A Jinja2 template's new result comes from Home
Assistant on its own, a moment after the state, and is sent when it
comes.
