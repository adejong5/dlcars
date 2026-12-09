<!-- Copied from docs/site-file/colors.md by tools/sitedocs; edit that file, not this one. -->

# Colors

Wherever the site file takes a color (`color` on a bar item or a section,
`stops` on a meter or readout), write one of:

- **A palette name**, listed below.
- **A theme variable:** `var(--level-high)`, `var(--active-color)`, …
- **A hex color:** `#ff9966`.

The palette (the component demo at `/_/components` shows each one):

<!-- generated: palette -->
`african-violet`, `almond`, `almond-creme`, `blue`, `bluey`, `butterscotch`, `gold`, `golden-orange`, `gray`, `green`, `ice`, `lilac`, `lima-bean`, `magenta`, `mars`, `moonlit-violet`, `orange`, `peach`, `red`, `sky`, `space-white`, `sunflower`, `tomato`, `violet-creme`
<!-- end generated -->

Color carries meaning in LCARS: give each category one color (security in
`mars`, network in `ice`) and keep it across pages. See
[the design language](../design/lcars.md#color-palette).

Palette names look different under each theme (`THEME`), but the names stay
the same, so a site file works with any theme. The colors a site file sets
are kept under every theme; leave `color` out to take the theme's colors.
See [Themes](https://github.com/adejong5/dlcars/blob/main/docs/design/themes.md).
