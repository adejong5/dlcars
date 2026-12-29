<!-- Copied from docs/site-file/converting.md by tools/sitedocs; edit that file, not this one. -->

# Converting a dashboard

A setting here that means the same as one in Home Assistant's dashboards,
[HA-LCARS](https://github.com/th3jesta/ha-lcars) or
[LCARdS](https://github.com/snootched/LCARdS) has the same name, takes the
same values and has the same default
([decision 0019](https://github.com/adejong5/dlcars/blob/main/decisions/0019-settings-follow-ha-ha-lcars-and-lcards.md)).
So a card from one of them mostly carries over: change its type, drop its
layout, and `check` says what's left.

The site file keeps its own structure: [pages](pages.md) of fixed size,
each a set of columns of [sections](sections.md), and
[controls](controls.md) defined once and placed by id.

## Card by card

| From | Here | What changes |
|---|---|---|
| LCARdS chart card (`custom:lcards-chart`) | a `chart` section | Nothing: keep `type: custom:lcards-chart` ([Charts](charts.md) lists the settings drawn on the server). |
| LCARdS slider card (`custom:lcards-slider`) | a `slider` section | Nothing: keep `type: custom:lcards-slider` ([Sliders](sliders.md)). |
| LCARdS button, Home Assistant's button or tile card, on an entity | a [control](controls.md) | Keep `name`, `entity`, `tap_action` (`toggle`, `perform-action` or `none`) and `state_classification`; the look is the console's. |
| LCARdS button with `tap_action: navigate` | a [panel](pages.md#panels) button | Keep `name` and `tap_action`; `navigation_path` is a page: `/climate`. |
| Home Assistant's entities or glance card, LCARdS's data grid | a `cells` section | Each entity is an item: `entity`, `name`, `unit`. |
| Home Assistant's gauge card | a `meters` or `readouts` item | Keep `entity`, `name`, `unit`, `min`, `max` and `segments` (`{ from, color }`); `severity` becomes `segments`. |
| Home Assistant's history graph or statistics graph | a `chart` section | Each entity is a source; `hours_to_show: 24` is `graph_span: 24h`. |
| Home Assistant's picture card | a [`picture`](pictures.md) section | Keep `type: picture`, `alt_text`, `fit_mode`, and an `image` in Home Assistant's `www` folder (`/local/…`); an image from elsewhere goes in the `images` folder beside the site file. |
| A heading card, or HA-LCARS's `header` classes | a section's `heading` | |
| A Home Assistant dashboard, and its views | a site file, and its [pages](pages.md) | The dashboard's `title` is the site's; a view's `path` and `title` are the page's. |

## Settings that keep their names

| Setting | Means, as in the source |
|---|---|
| `title` | The site's name, and a page's (a Home Assistant dashboard's and view's) |
| `path` | A page's address in its site (a Home Assistant view's) |
| `name` | An item's caption, a control's or button's text (Home Assistant, LCARdS) |
| `unit`, `min`, `max` | As on Home Assistant's gauge and entity cards |
| `float_precision` | Decimal places (LCARdS's chart sources) |
| `segments` | Colors by value, `{ from, color }` (Home Assistant's gauge card) |
| `columns` | A pill grid's columns (Home Assistant's grid card) |
| `fit_mode` | How a picture fills its box: `cover`, `contain`, `fill` (Home Assistant's picture cards) |
| `tap_action` | `action`, `perform_action`, `data`, `target`, `navigation_path`, `confirmation` (Home Assistant, LCARdS) |
| `state_classification` | `active`, `inactive`, `else` (LCARdS) |
| `animations` | `preset`, `trigger`, `while`, `duration`, `essential_motion` (LCARdS's card animations: [Items](items.md#animations)) |
| Colors | `var(--lcars-…)` (HA-LCARS), `var(--lcards-…)` (LCARdS), CSS colors ([Colors](colors.md)) |

## What doesn't carry over

- **Layout:** `grid_options`, `layout_options`, `view_layout`,
  `visibility`, `uix` and `card_mod` place a card in its dashboard; a
  section's place is its column. `check` warns that it ignores them.
- **What runs in the browser:** LCARdS's rules, animations, sounds and
  data sources, templates in settings that take none
  ([Templates](templates.md) lists those that do), and actions that open
  Home Assistant's dialogs (`more-info`, `assist`). A console gets
  server-drawn HTML, so these are errors with the reason.
- **Card types with no section:** a camera, a map, a media player's
  controls, a picture of an entity (`image_entity`, the picture entity and
  picture glance cards). Show the entity's state in `cells`, or leave it on Home
  Assistant's own dashboard.

## A worked example

An LCARdS button and an HA gauge card:

```yaml
type: custom:lcards-button
entity: lock.front_door
preset: lozenge
text: { name: { content: Front Door, show: true } }
tap_action: { action: toggle }
state_classification: { inactive: [locked], else: active }
```

```yaml
type: gauge
entity: sensor.cpu_usage
name: CPU
unit: "%"
min: 0
max: 100
segments:
  - { from: 0, color: green }
  - { from: 85, color: red }
grid_options: { columns: 6 }
```

become a control and a meter:

```yaml
controls:
  front_door:
    name: Front Door
    entity: lock.front_door
    tap_action: { action: toggle, confirmation: true }   # a lock asks first
    state_classification: { inactive: [locked], else: active }

pages:
  - path: systems
    title: Systems
    quick_actions: [front_door]
    columns:
      - - heading: Load
          type: meters
          items:
            - entity: sensor.cpu_usage
              name: CPU
              unit: "%"
              min: 0
              max: 100
              segments:
                - { from: 0, color: green }
                - { from: 85, color: red }
```
