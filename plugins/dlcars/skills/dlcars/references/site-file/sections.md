<!-- Copied from docs/site-file/sections.md by tools/sitedocs; edit that file, not this one. -->

# Sections

A section is one group on a page: a heading and its readouts, or a framed
cluster of controls. Its `kind` sets how it looks.

<!-- generated: section-kinds -->
| `kind` | Shows | Settings |
|---|---|---|
| `cells` | labelled state pills | `heading`, `items`, `pill_cols` |
| `bars` | horizontal bar rows | `heading`, `items` |
| `meters` | segmented vertical meters | `heading`, `items` |
| `readouts` | a stacked readout panel | `heading`, `items`, `color` |
| `cascade` | a data cascade, 3 cells per column | `heading`, `items` |
| `controls` | a bezel of toggle pills | `heading`, `groups`, `pill_cols`, `color` |
| `chart` | a [chart](charts.md) of its sources | `heading`, `chart_type`, `graph_span`, `height`, `yaxis`, `state_bands`, `style`, `sources` |
| `slider` | an LCARdS [slider](sliders.md) that shows and sets an entity's value | `heading`, `height`, `entity`, `preset`, `component`, `control`, `style`, `text`, `ranges_attribute`, `state_attribute` |
<!-- end generated -->

[Components](../design/components.md) has a picture of each.

<!-- generated: sections -->
| Setting | Required | Meaning |
|---|---|---|
| `kind` | yes | What the section shows: `cells`, `bars`, `meters`, `readouts`, `cascade`, `controls`, `chart`, `slider`. |
| `heading` |  | The section's title: a text bar, or for `controls` the bezel's top piece. |
| `items` |  | Every kind but `controls` and `chart`: the readouts, each naming an entity ([Items](items.md)). |
| `groups` |  | `controls`: lists of control ids, one list per bezel piece (below). |
| `pill_cols` |  | `cells` and `controls`: the pill grid, `1` for wide rows or `3` for a dense array; default 2 across. |
| `color` |  | `controls`: the bezel [colour](colours.md); `readouts`: the readout shell colour. |
<!-- end generated -->

A setting that a section's kind doesn't take is an error.

## Controls sections

A `controls` section lists `groups` instead of `items`: a list of lists of
control ids ([Controls](controls.md)). Each group fills one piece of the
bezel: the last group the bottom piece, earlier groups middle pieces.

```yaml
- heading: Lighting
  kind: controls
  pill_cols: 3
  color: gold
  groups:
    - [hall, kitchen, lounge]    # middle piece: indoor
    - [porch, garden]            # bottom piece: outdoor
```

## Data cascade

A `cascade` stacks its items three to a column, left to right, so order them
in threes: for example usage, temperature and load for each of several
machines. Cascade cells show numbers only, so its items take no `label`.
