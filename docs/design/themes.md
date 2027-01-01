# Themes

A theme recolors a page; the layout, the site file and the meaning of each
color stay the same. A site file chooses its pages' theme with `theme`, for
the site or a page, by name, from an entity or with a template
([Themes](../site-file/pages.md#themes)). `THEME` (the app's **Default
theme**) is the theme of pages that choose none, and of the Core:

![Every theme on the same page](../img/themes.webp)

Duotronic LCARS's own themes are `classic` (the default), `lower-decks`,
`lower-decks-padd` and `nemesis-blue`. The others take their colors from
elsewhere, and the name's prefix says where:

- **`ha-lcars-*`:** one for each theme of
  [HA-LCARS](https://github.com/th3jesta/ha-lcars), the LCARS theme for Home
  Assistant's own screens. Pick the one you use there and your dashboards
  match it.
- **`lcards-*`:** HA-LCARS's accent themes for
  [LCARdS](https://github.com/snootched/LCARdS) cards.

| Theme | HA-LCARS theme |
|---|---|
| `ha-lcars-25c` | LCARS 25C |
| `ha-lcars-breen` | LCARS Breen |
| `ha-lcars-cardassia` | LCARS Cardassia |
| `ha-lcars-classic` | LCARS Classic |
| `ha-lcars-default` | LCARS Default |
| `ha-lcars-kronos` | LCARS Kronos |
| `ha-lcars-lower-decks-i` | LCARS Lower Decks I |
| `ha-lcars-lower-decks-ii` | LCARS Lower Decks II |
| `ha-lcars-modern` | LCARS Modern |
| `ha-lcars-navigation` | LCARS Navigation |
| `ha-lcars-nemesis-blue` | LCARS Nemesis Blue |
| `ha-lcars-picard-i` | LCARS Picard I |
| `ha-lcars-picard-ii` | LCARS Picard II |
| `ha-lcars-red-alert` | LCARS Red Alert |
| `ha-lcars-romulus` | LCARS Romulus |
| `ha-lcars-tng` | LCARS TNG |
| `ha-lcars-tngbuttons` | LCARS TNGbuttons |
| `ha-lcars-transporter` | LCARS Transporter |
| `ha-lcars-zeldaar` | LCARS Zeldaar |
| `lcards-picard-blue-accent` | LCARS Picard [LCARdS Blue Accent] |
| `lcards-picard-red-accent` | LCARS Picard [LCARdS Red Accent] |

The HA-LCARS and LCARdS themes use their dark-mode colors: dashboards are always dark.
HA-LCARS's alert variants (*LCARS 25C (Red Alert)* and the like) are states
of another theme and aren't offered.

## How HA-LCARS colors map onto Duotronic LCARS

HA-LCARS gives each theme a handful of **roles** (`--lcars-ui-primary`,
`--lcars-card-top-color`, …), each with a text color for writing on it.
Home Assistant's screens and [LCARdS](https://github.com/snootched/LCARdS)
cards use those roles for particular jobs, and Duotronic LCARS gives each role the
same job:

| HA-LCARS role | In HA-LCARS | In LCARdS | In Duotronic LCARS |
|---|---|---|---|
| `ui-primary` | The header bar and the sidebar background | The elbows of the shell | The frame: both elbows, the sidebar and the bars leaving the elbows |
| `ui-secondary` | Sidebar items | | Page panels in the sidebar; controls that are off in a sidebar of buttons; body text; the data cascade |
| `ui-tertiary` | Home Assistant's primary color: switches that are on, sliders, links; the selected sidebar item; the header clock | A button that is on; lines | Lit controls and two-state cells that are on; the current page's panel; the banner; links; one header accent |
| `ui-quaternary` | The secondary background, tooltips | The shell's second elbow segment | Controls and two-state cells that are off; unused sidebar positions; header segments |
| `card-top-color` | The header elbow above a group of cards | An elbow's header | The top bezel piece of a control cluster; section heading bars; cells |
| `card-mid-color` | The side bars beside a group of cards | | Middle bezel pieces; the caps of section heading bars; cells |
| `card-bottom-color` | The footer elbow below a group of cards | An elbow's footer | The bottom bezel piece; a header segment |
| `card-button-color` | Buttons and entity rows | A button at rest; a slider's filled track | Status cells; bar fills |
| `ui-text-heading` | Heading card titles | | Section titles and other headings |

Each fill takes the role's own text color. Where HA-LCARS's text color
doesn't reach a contrast of 4.5:1 on its fill, black or white is used,
whichever reads better.

[Charts](../site-file/charts.md) take the colors LCARdS draws them in over
HA-LCARS: HA-LCARS's orange and blue, then LCARdS's yellow, green, light
orange and light blue for the series, HA-LCARS's gray for the grid, its
light gray for the labels and its orange for a gauge's value. HA-LCARS keeps
these in its shared palette, so they are the same in every theme.

Two things don't change with the theme, because their color carries a
meaning: the **alert red**, and any color the **site file** sets.

The **level colors**, the low, medium and high of meters, readouts and
gauges, carry a meaning too, but in their order, not in the colors
themselves. A theme may set its own, as long as they read from low to high
at a glance, as the LCARS specification's
[C6](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c6-levels-read-as-low-medium-and-high-at-a-glance)
asks: from cool to hot (a blue, a yellow or orange, a red) or from dark to
light, each a plain step from the next. `TestLevelColorsReadInOrder`, in
`internal/render`, checks every theme's three. A theme that sets none
keeps `ice`, `gold` and `mars`, as the HA-LCARS themes do: HA-LCARS's own
status colors don't read in order, and its error color is a near-black red
in most themes.

## Writing a theme

A theme is a stylesheet, `internal/render/static/theme-<name>.css`, loaded
after the base and component sheets; it re-declares color variables and
nothing else, and every served stylesheet follows the
[old-browser CSS rules](../development/css.md).

- **Duotronic LCARS's themes** point the base's color slots (`--elbow-upper`,
  `--block-4-fill`, `--upper-seg-1`, `--textbar-fill`, …, listed at the top of
  `lcars.compat.css`) and the component roles below at colors.
- **HA-LCARS and LCARdS themes** are generated: `go run ./tools/halcars` reads
  HA-LCARS's `themes/lcars.yaml` and writes one file of role colors per
  theme, and `static/ha-lcars.css` (hand-written) maps the roles onto the
  slots. Rerun the tool when HA-LCARS changes; edit the mapping to change
  where a role is used. [Decision 0011](../../decisions/0011-ha-lcars-themes.md)
  explains the split.

The component roles, with their defaults in `components.compat.css`:

| Role | Colors |
|---|---|
| `--active-color`, `--active-text` | Controls and two-state cells that are on; the readout shell when the site file sets no color |
| `--inactive-color`, `--inactive-text` | Controls and two-state cells that are off: a dim color, with text that reads on it at 4.5:1 or more |
| `--side-off-color`, `--side-off-text` | Controls that are off in a sidebar of buttons (a panel's `buttons`, the site's `sidebar`): a pale or dim color of the theme, in place of `--inactive-color` |
| `--unavailable-color`, `--unavailable-text` | Controls, cells and readouts whose entity is unavailable or unknown, and a weather alert's: dimmer than off, as LCARdS draws them (its gray-dark, with its error color for text); under HA-LCARS, the theme's `--lcars-card-button-unavailable` where it has one |
| `--here-color`, `--here-text` | The current page's sidebar block |
| `--nav-text` | Text on the sidebar blocks, where it reads on them |
| `--highlight-color` | Values and labels on black |
| `--bar-fill-color` | Bar fills when the site file sets no color |
| `--bezel-top-color`, `--bezel-mid-color`, `--bezel-bottom-color` | The pieces of a control cluster's bezel when the site file sets no color |
| `--pill-1-color` … `--pill-6-color`, `--pill-1-text` … | Status cells, by position |
| `--level-low`, `--level-mid`, `--level-high` | The default meter, readout and gauge colors, low to high, in an order read at a glance |
| `--chart-1-color` … `--chart-6-color` | [Chart](../site-file/charts.md) series, in order, when the site file sets no color |
| `--chart-grid-color`, `--chart-axis-color` | A chart's grid lines and its axis labels |
| `--chart-threshold-color` | Threshold lines that set no color |
| `--chart-value-color` | The value in the middle of a gauge |
| `--chart-inactive-color`, `--chart-inactive-text` | Inactive states on a timeline |

A theme sets fills; the text on them stays readable without its help. For
each theme the server works out the text on the frame's fills (the elbows,
the home block, the sidebar blocks), the status pills and the palette
colors, and on every fill that has its own text color (`--active-text`,
`--lcars-ui-secondary-text`, …): the theme's text where it reaches a
contrast of 4.5:1 on the fill, else black or white, whichever reads better
([C8](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c8-usable-controls-have-a-contrast-of-at-least-45-to-1)).
The page has them after the theme's stylesheet, as `--block-4-text`,
`--home-text`, `--orange-text` and so on (`render.ThemeText`). An alert
works them out again on its own colors. `TestTextContrast`, in
`internal/server`, checks every theme, normally and in each alert.
