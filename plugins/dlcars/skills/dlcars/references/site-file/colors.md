<!-- Copied from docs/site-file/colors.md by tools/sitedocs; edit that file, not this one. -->

# Colors

Wherever the site file takes a color (`color` on a bar item or a section,
a meter's or readout's `segments`), write one of:

- **A palette name**, listed below: `gold`. It follows the theme.
- **An HA-LCARS color:** `var(--lcars-orange)`, any of HA-LCARS's named
  colors. A role, such as `var(--lcars-ui-tertiary)` or
  `var(--lcars-card-button-color)`, follows an HA-LCARS theme and takes its
  LCARS Default color under the others.
- **An LCARdS color:** `var(--lcards-orange)`, `var(--lcards-blue-light)`,
  any of LCARdS's palette, in its normal (green alert) colors.
- **A theme variable:** `var(--level-high)`, `var(--active-color)`, …
- **A CSS color:** a name (`darkorange`, `transparent`; where it is also
  a palette name, such as `gold`, the palette's), `#ff9966`, or
  `rgb()`, `rgba()`, `hsl()` or `hsla()` with 3 or 4 numbers and commas
  (`rgba(255, 153, 0, 0.5)`), which old browsers read.

A `var()` may have a fallback, as LCARdS suggests:
`var(--lcars-ui-tertiary, var(--lcards-orange))`. LCARdS's color functions
(`alpha()`, `darken()` …), `theme:` paths and `match-light` are worked out
by LCARdS in the browser, so they are errors here.

The palette (the component demo at `/_/components` shows each one):

<!-- generated: palette -->
`african-violet`, `almond`, `almond-creme`, `blue`, `bluey`, `butterscotch`, `gold`, `golden-orange`, `gray`, `green`, `ice`, `lilac`, `lima-bean`, `magenta`, `mars`, `moonlit-violet`, `orange`, `peach`, `red`, `sky`, `space-white`, `sunflower`, `tomato`, `violet-creme`
<!-- end generated -->

Color carries meaning in LCARS: give each category one color (security in
`lilac`, network in `sky`) and keep it across pages. Keep `mars` and `red`
for what shows a state: they tell a high level and an alert, and
[`dlcars check` warns](README.md#design-warnings) about them on a section,
a label or a page link. See
[the design language](../design/lcars.md#color-palette).

Palette names look different under each theme (`THEME`), but the names stay
the same, so a site file works with any theme. The colors a site file sets
are kept under every theme; leave `color` out to take the theme's colors.
See [Themes](https://lcars.duotronic.dev/design/themes).
