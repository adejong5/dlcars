<!-- Copied from docs/site-file/sections.md by tools/sitedocs; edit that file, not this one. -->

# Sections

A section is one group on a page: a heading and its readouts, or a framed
cluster of controls. Its `type` sets how it looks.

<!-- generated: section-kinds -->
| `type` | Shows | Settings |
|---|---|---|
| `cells` | labeled state pills | `heading`, `items`, `columns` |
| `bars` | horizontal bar rows | `heading`, `items` |
| `meters` | segmented vertical meters | `heading`, `items` |
| `readouts` | a stacked readout panel | `heading`, `items`, `color` |
| `cascade` | a data cascade, 3 cells per column | `heading`, `items` |
| `controls` | a bezel of toggle pills | `heading`, `groups`, `columns`, `color` |
| `chart` | a [chart](charts.md) of its sources | `heading`, `chart_type`, `graph_span`, `refresh`, `height`, `yaxis`, `state_bands`, `style`, `sources` |
| `slider` | an LCARdS [slider](sliders.md) that shows and sets an entity's value | `heading`, `height`, `width`, `refresh`, `entity`, `preset`, `component`, `control`, `style`, `text`, `ranges_attribute`, `state_attribute` |
| `picture` | an image file, bare or in a frame ([Pictures](pictures.md)) | `heading`, `image`, `image_entity`, `alt_text`, `frame`, `height`, `width`, `fit_mode`, `inline`, `tap_action` |
| `weather` | a weather entity's conditions over a planet, as a sensor scan ([Weather](weather.md)) | `heading`, `entity`, `show`, `condition`, `alert`, `latitude`, `longitude` |
<!-- end generated -->

[Components](../design/components.md) has a picture of each.

<!-- generated: sections -->
| Setting | Required | Meaning |
|---|---|---|
| `type` | yes | What the section shows: `cells`, `bars`, `meters`, `readouts`, `cascade`, `controls`, `chart`, `slider`, `picture`, `weather`. A card copied from LCARdS may keep its own: `custom:lcards-chart` is `chart`, `custom:lcards-slider` is `slider`. |
| `heading` |  | The section's title: a text bar, or for `controls` the bezel's top piece, and for a `picture` in the image frame the frame's title. A [template](templates.md#page-level-texts) shows its result, live (in a picture's frame, the result when the page loads). |
| `items` |  | Every type but `controls`, `chart`, `slider` and `picture`: the readouts, each naming an entity ([Items](items.md)). |
| `groups` |  | `controls`: lists of control ids, one list per bezel piece (below); an id may be `{ control, show_name, show_state, state_content }` ([What a button shows](controls.md#what-a-button-shows)). |
| `columns` |  | `cells` and `controls`: the pill grid's columns, as Home Assistant's grid card's: `1` for wide rows, `2` (the default) or `3` for a dense array. Which ends of each pill are rounded: [Pill corners](sections.md#pill-corners). |
| `color` |  | `controls`: the bezel [color](colors.md); `readouts`: the readout shell color. A [template](templates.md#page-level-texts) shows its result, live. |
<!-- end generated -->

A setting that a section's type doesn't take is an error.

## Cards from Home Assistant and LCARdS

Settings that mean the same here as in Home Assistant, HA-LCARS or LCARdS
have the same names, so a card copied from a dashboard needs few changes
([Converting a dashboard](converting.md)):

- **LCARdS's chart and slider cards** are sections as they are: keep
  `type: custom:lcards-chart` or `type: custom:lcards-slider` with the
  card's settings ([Charts](charts.md), [Sliders](sliders.md)).
- **Home Assistant's layout settings** (`grid_options`, `layout_options`,
  `view_layout`, `visibility`, `uix`, `card_mod`) place a card in its
  dashboard. A section's place is its column, so `check` warns that they
  are ignored, and the file still loads.

## Pill corners

A `cells` or `controls` section lays its pills out `columns` across, and
chooses which ends of each pill are rounded:

- An end beside another pill in its row is square.
- The other ends are rounded or square at random, the same on every load
  and on every page that shows the pill.
- A pill alone in its section, or in its group of controls, is rounded at
  both ends.

`rounded` on an item, or on a control in a group, says which ends are
rounded instead: `both`, `none`, `left` or `right`.

```yaml
- type: cells
  columns: 3
  items:
    - { entity: binary_sensor.demo_wan, name: WAN, rounded: left }
    - { entity: sensor.demo_gateway, name: Gateway }          # square: a pill on each side
    - { entity: switch.demo_filter, name: Filter, rounded: right }
- heading: Lighting
  type: controls
  groups:
    - [hall, { control: kitchen, rounded: right }]
```

A page's `quick_actions`, under the banner, are always rounded at both ends.

## Controls sections

A `controls` section lists `groups` instead of `items`: a list of lists of
control ids ([Controls](controls.md)). Each group fills one piece of the
bezel: the last group the bottom piece, earlier groups middle pieces.

```yaml
- heading: Lighting
  type: controls
  columns: 3
  color: gold
  groups:
    - [hall, kitchen, lounge]    # middle piece: indoor
    - [porch, garden]            # bottom piece: outdoor
```

## Data cascade

A `cascade` stacks its items three to a column, left to right, so order them
in threes: for example usage, temperature and load for each of several
machines. Cascade cells show numbers only, so its items take no `name`.
