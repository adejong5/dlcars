<!-- Copied from docs/site-file/colours.md by tools/sitedocs; edit that file, not this one. -->

# Colours

Wherever the site file takes a colour (`color` on a bar item or a section,
`stops` on a meter or readout), write one of:

- **A palette name**, listed below.
- **A theme variable:** `var(--level-high)`, `var(--active-color)`, …
- **A hex colour:** `#ff9966`.

The palette (the component demo at `/_/components` shows each one):

<!-- generated: palette -->
`african-violet`, `almond`, `almond-creme`, `blue`, `bluey`, `butterscotch`, `gold`, `golden-orange`, `gray`, `green`, `ice`, `lilac`, `lima-bean`, `magenta`, `mars`, `moonlit-violet`, `orange`, `peach`, `red`, `sky`, `space-white`, `sunflower`, `tomato`, `violet-creme`
<!-- end generated -->

Colour carries meaning in LCARS: give each category one colour (security in
`mars`, network in `ice`) and keep it across pages. See
[the design language](../design/lcars.md#colour-palette).

Palette names look different under each theme (`THEME`), but the names stay
the same, so a site file works with any theme. The colours a site file sets
are kept under every theme; leave `color` out to take the theme's colours.
See [Themes](https://github.com/adejong5/dlcars/blob/main/docs/design/themes.md).
