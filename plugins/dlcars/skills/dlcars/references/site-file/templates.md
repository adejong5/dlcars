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
button's; a theme, the alert overlay's texts and an `entity` template
have none.

## Where they go

| Where | Settings that may be templates | When a new result shows |
|---|---|---|
| The site ([Pages](pages.md)) | `site`, `theme` ([Themes](pages.md#themes)) | the name: its text swapped on every page; the theme: every page that follows it loads again, at most once in 30 seconds |
| A page | `title`, `banner`, `theme` | the title and banner: their texts swapped; the theme: the page loads again, at most once in 30 seconds |
| A section | `heading`; `color` (`controls`, `readouts`) | its heading's text, or its color's rule, swapped |
| A sidebar's page link or label, the frame's or a panel's | `name`; a link's `navigation_path` | the name: its text swapped; the link: the button swapped |
| A picture ([Pictures](pictures.md)) | its `tap_action`'s `navigation_path` | its link swapped, laid over the picture |
| The alert overlay, and each of its conditions ([Alerts](alerts.md#the-overlay)) | `alert_text` and `sub_text`; `dismiss_mode`, `auto_dismiss_seconds`, `display`, and the band's `position`, `height` and `emblem` | the texts: redrawn while the overlay shows; the others: when an alert next shows it |
| An item in cells, bars, meters, readouts or a cascade ([Items](items.md)) | `name`, `unit`, `float_precision`, `min`, `max`, `segment_count`, `color`, each of `states`' words, each segment's `from` and `color`, each animation's `while` | the item redrawn; in a cascade, the whole cascade |
| A control ([Controls](controls.md)), or a control in a place | `name`; `color` and `text_color`, one color or each of `active`, `inactive` and `unavailable`; `state_classification: { active: … }` | its buttons redrawn, wherever they show |
| An entity button ([Entity buttons](pages.md#entity-buttons)) | `name`, each of `states`' words, `color` and `text_color` | the button redrawn |
| A control's `perform-action` ([Controls](controls.md#templates-in-an-action)) | `perform_action`, each value in `data` at any depth, each id in `target` | nothing redrawn: read at each press |
| A chart ([Charts](charts.md)) | each `yaxis`' `min` and `max`; each threshold's `value`, `label` and `color`; `refresh` | a chart over time: at its next redraw on its timer; a pie, donut or gauge: redrawn at once; `refresh`: from the chart's next drawing |
| A chart's source | `name`, `unit`, `float_precision`, `color` | as the chart's |
| A slider ([Sliders](sliders.md)) | its `control`'s `min`, `max`, `step` and `locked`; Jinja2 anywhere in its `style` and `text` ([below](#templates-in-drawings)); `refresh` | the slider redrawn; `refresh`: from its next redraw |
| Items, chart sources, controls, entity buttons and sliders | `entity` ([below](#an-entity-written-as-a-template)) | what shows it redrawn; a chart drawn again with the new entity's history |
| **Layout:** a page ([below](#layout-settings)) | `screen`; each column's `width` | ⚠️ **the whole page reloads** on every console showing it, at most once in 30 seconds |
| **Layout:** a chart, slider or picture section | the chart's `height`; the slider's or picture's `height` and `width` | ⚠️ **every page showing it reloads** (a panel's: every page), at most once in 30 seconds |
| **Structure:** anywhere else ([below](#structural-templates)) | any other setting, such as a page's `slug` or a section's `type`; a whole list, such as `items` | ⚠️ **the site is built again, and every page it changes reloads** (a slug, a title or a site setting: every page), at most once in 30 seconds |

Each template runs once per change on the server, however many consoles
show it ([When they run again](#when-they-run-again)); the last column is
what each console then does. A swapped text or rule is the least work, a
page loaded again the most.

> [!WARNING]
> A theme, layout or structural template can load the whole page again
> on every console showing it. Carefully consider how frequently the template
> result will change and if the server and console hardware can support
> it.

A preset's template is the item's that takes it, unless the item writes
the setting itself. A place's own colors replace the control's, templates
included.

A template in any other setting is a
[structural template](#structural-templates).

## Page-level texts

The site's name, a page's title and banner, a section's heading and
color, and a sidebar's page links' and labels' names show their templates'
results in **live slots**: a new result swaps only that text on every
console showing it, and no page loads again.

```yaml
site: "{{ states('input_text.ship_name') }}"
pages:
  - slug: bridge
    title: "[[[ return states['sun.sun'].state === 'below_horizon' ? 'Night watch' : 'Bridge' ]]]"
    columns:
      - - type: readouts
          heading: "{states.input_select.deck.state}"
          color: "[[[ return states['binary_sensor.hull_breach'].state === 'on' ? 'red' : 'blue' ]]]"
          items: [{ entity: sensor.demo_temperature }]
```

- **No entity:** these settings have none, so `{entity.…}` doesn't apply;
  `{states.…}`, JavaScript and Jinja2 do. The site's name and the frame's
  sidebar read the site's `variables`; a page's title, banner and sections
  read the page's.
- **Until a result:** the site's name shows `LCARS`, a title the page's
  slug, a banner its default, a page link's name its page's title, a
  heading nothing, and a color the theme's. A page without a `banner`
  follows its title's and the site's name's results.
- **Where they show:** a title in its page's sidebar block on every page,
  in page links without a `name`, and in the default banner; the browser
  tab's title takes the result when the page loads. A heading in a
  picture's frame takes the result when the page loads.

## Layout settings

A page's `screen`, its columns' widths, and a chart's, slider's or
picture's size lay the page out, so they can't change in place: a page is
drawn with their results, and a new result **loads again every page it
lays out**, on every console showing it.

```yaml
pages:
  - slug: bridge
    title: Bridge
    screen: "{{ 'kiosk' in states('input_select.bridge_display') and '1280x800' or '1920x1080' }}"
    columns:
      - - type: chart
          height: "[[[ return states['input_boolean.chart_focus'].state === 'on' ? '24rem' : '12rem' ]]]"
          sources: [{ entity: sensor.demo_temperature }]
```

- **At most once in 30 seconds** a page loads again, for its layout and
  its theme together: a result that changes again within them loads the
  page once when they end, with the results of then.
- **Until a result**, each setting takes its default: the screen
  `1920x1080`, a column 400 px, and a section's own size. `dlcars check`
  checks the page with these defaults: whether its columns fit, and its
  sidebar.
- **A result is checked** as the site file's value is: a screen within its
  limits, and a size in pixels or `px`, `rem`, `em` or `vh`. One that
  isn't keeps the last good value, and the Core says why.
- **A page link's** `navigation_path`, a sidebar's or a picture's, lays
  nothing out: its result swaps the button, or the picture's link, in
  place, as a [page-level text](#page-level-texts) does. Until a result the link has
  no page, so it shows as a label, and `dlcars check` counts it as linking
  any page. A result must be `/` and one of the site's pages; one that
  isn't keeps the last good page.
- Any other setting written as a template is a
  [structural template](#structural-templates).

## Structural templates

A template in any setting the table above doesn't name, such as a page's
`slug`, a section's `type` or `pill_cols`, or in place of a whole list,
is a **structural template**. The site file is then a template of
itself: the site is built from the file with each structural template's
result in its place, and **built again when a result changes**, as when
the file is edited: the pages the new build changed reload on every
console.

```yaml
pages:
  - slug: deck
    title: Deck
    columns:
      - - type: "{states.input_select.deck_view.state}"   # cells or readouts
          # an item for each of the bridge's sensors, as JSON
          items: "[[[ return JSON.stringify(Object.keys(states).filter(id => id.startsWith('sensor.bridge_')).map(id => ({ entity: id }))) ]]]"
```

- **Until every structural template has a result**, the site has no
  pages: a console asking for one waits a moment, then the Core shows
  what the site waits for. A structural template that fails keeps the
  last good site (or none), and the Core shows its error at its line.
- **A result in place of a list or a mapping** is read as YAML or JSON
  when it begins with `[` or `{`, or runs over several lines:
  `[{ "entity": "sensor.a" }, { "entity": "sensor.b" }]`. Any other
  result is a value, typed as YAML types it: `3` is a number.
- ⚠️ **A list or mapping result is read as part of the site file.** It
  can't hold an action (`tap_action`, `hold_action`, `perform_action`,
  `service`, `data`, `target`) or a template, but the controls of the
  entities it names act as they would in the file. Build one only from
  states you control, never from one a person or device outside your
  home can set (a text helper anyone may edit, an MQTT topic, a calendar
  or a media title).
- **A result that makes a site the file couldn't be** (an unknown type, a
  slug used twice) keeps the last good site, and the Core shows its
  problems at the template's line. A result written as a template is
  refused: a result is never run as one.
- **At most once in 30 seconds** the site is built again: a result that
  changes again within them builds it once when they end.
- **Variables:** a structural template on a page reads the page's
  variables, and anywhere else the site's. It has no entity.
- **A changed slug:** consoles on the old page go to the site's first
  page, as when a page is taken out of the file.
- **Not structural:** templates in `variables` and `presets`, which are
  read where they are used, and in a slider's `style` and `text`, which
  LCARdS's slider runs.
- `dlcars check` lists a file's structural templates and checks the rest
  when the server builds the site; the Core shows the problems of each
  build.

## An entity written as a template

An item's, a control's, an entity button's or a slider's `entity` may be
a template whose result is an entity id:

```yaml
variables:
  room: bridge
controls:
  room_light:
    name: Light
    entity: "light.{variables.room}"
pages:
  - slug: climate
    title: Climate
    columns:
      - - type: readouts
          items:
            - entity: "{{ states('input_select.watched_sensor') }}"
```

It shows the entity the template names now, and follows it: a change of
the entity, or a new result that names another, redraws what shows it.
The element's other templates read that entity as `entity`.

- A press of a control, or a move of a slider, acts on the entity its
  button or slider was drawn with, so a press doesn't land on an entity
  that came while the console still showed the last. A toggle takes its
  action from that entity's domain.
- A result that isn't an entity id keeps the entity it named last, and
  the Core shows why; before the first good one, the element shows
  `unavailable`, as it does for an entity Home Assistant doesn't have.
- `dlcars check` doesn't look such an entity up: it is known only when
  the template runs.

## Templates in drawings

Charts and sliders are drawn on the server, and the alert overlay when an
alert shows it. Each is drawn with its templates' results at the time,
and drawn again on its stream when a result changes, as when one of its
entities does:

- **A chart** follows a templated source's entity as a readout does: when
  the template names another entity, the chart is drawn again with that
  entity's history. Otherwise a chart over time shows its entities' new
  states and its other templates' new results when it is next drawn on
  its timer, and a pie, donut or gauge is drawn again with each change. A
  threshold whose `value` has no result yet isn't drawn.
- **A slider's** `control` templates may be any of the three kinds. In its
  `style` and `text`, LCARdS's card runs `[[[ … ]]]` and tokens itself
  ([Sliders](sliders.md#markers-that-follow-other-entities)); Jinja2 is
  rendered by Home Assistant, and its result put in the setting's place
  before the slider is drawn. A setting whose template has no result
  yet is left out, for LCARdS's default.
- **The alert overlay's** settings are read when an alert shows it; a
  condition's setting, written out or a template, replaces the
  overlay's.

A result in a slider's `style` or `text` is taken as written, into the
slider's drawing: one written as a template (`[[[ … ]]]`, a token or
Jinja2) is refused, so it isn't run a second time. A template that puts
a state's text in such a setting trusts that text as much as the site
file: a result can change the drawing's markup, not only its words.

```yaml
- type: slider
  entity: climate.bridge
  control:
    attribute: temperature
    min: "{{ state_attr('climate.bridge', 'min_temp') }}"
    max: "{{ state_attr('climate.bridge', 'max_temp') }}"
  text:
    name: { content: "{{ area_name('climate.bridge') | upper }}" }
```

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
- **An entity id** (`entity`, `target`'s `entity_id`): `domain.object_id`.
  A `target` result may be several ids, separated by commas or as a JSON
  list (`["light.bridge", "light.galley"]`).
- **An action** (`perform_action`): `domain.action`, like `light.turn_on`.
- **A `data` value**: a result that reads as JSON is that value (`21.5`
  a number, `true`, `[255, 0, 0]` a list), any other is text, as Home
  Assistant's scripts take a template's result.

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
gives a good one. An action's templates are worked out when the control
is pressed, from their current results: a press waits up to a second for
a first one, and up to 2 seconds for a JavaScript or token template to
run again for a change it hasn't run for yet (a Jinja2 template's new
result comes from Home Assistant a moment after the change). A result an
action can't take, or none, makes the press do nothing, with a warning in
the server's log. A JavaScript template gets 1 second; one that takes
longer counts as an error and isn't run again for a minute.

A Jinja2 template with no result yet, because Home Assistant is offline
or can't render it (in mock mode, any but `{{ states('…') }}`), shows its
own text in a setting of text, and the cell, bar, readout, meter, button
or cascade cell showing it is dimmed until a result comes. The Core says
why. A setting of any other kind takes its default meanwhile; once a
template has given a result, it keeps its last one through a failure.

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
