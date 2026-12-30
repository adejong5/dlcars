# Stylesheets

Duotronic LCARS runs on old browsers ([decision 0001](../../decisions/0001-old-hardware-is-a-primary-constraint.md)),
so its CSS is hand-written for a ~2017 baseline
([decision 0007](../../decisions/0007-compat-css-is-the-source.md),
[decision 0018](../../decisions/0018-our-own-lcars-stylesheet.md)).

## The two stylesheets

- `internal/render/static/lcars.compat.css` is the look: the page frame, text,
  the basic components, the palette and the `classic` theme.
- `internal/render/static/components.compat.css` is the Duotronic LCARS component
  layer.

Theme overlays (`theme-<name>.css`, chosen with `THEME`) load after both.

## Which stylesheet a rule goes in

The page frame (`.frame` and its parts), text, and the basic components
(text bars, buttons, pills, lists, the accordion, the data cascade, the
picture frame, the gallery) belong to `lcars.compat.css`; Duotronic LCARS's own
components, the dashboard frame (`.dash-frame`) and site panels belong to
`components.compat.css`. Every element is `border-box`.

## Old-browser rules

Every rule must work on the baseline browsers:

- `@media` breakpoints instead of `clamp()`, `min()`, `max()`
- physical properties (`margin-left`) instead of logical ones
  (`margin-inline-start`)
- sibling margins instead of flex `gap`; `grid-gap` instead of grid `gap`
- no `:has()`, `:is()`, `:where()` or `:focus-visible`, no `text-box`, no
  `inset` shorthand, no `@container` or `@layer`
- `transform` instead of the `rotate`, `scale` and `translate` properties,
  padding instead of `aspect-ratio`, and `rgba()` instead of `#rrggbbaa`
- `-moz-fit-content` before each `fit-content`, for Firefox before 94
- `align-content` only in a rule that also sets `display: flex` or `grid`:
  on a block container it is ignored before 2024 (use a flex column with
  `justify-content`)

After any CSS change run `go run ./tools/cssgen`: it fails if modern syntax
slipped in.

The lint knows only the features it lists, so `tools/oldcheck` checks what
an old browser actually does. It renders every page of the example site at
several screen sizes, and the Core's tabs, in Chrome 103 (a Chromium
snapshot, downloaded once to `tools/oldcheck/browsers/`) and in a current
Chromium, and compares every element's box:

```sh
cd tools/oldcheck
npm install && npx playwright install chromium   # first time
npm run check                                    # Linux x64
```

It builds the server itself and serves each response to both browsers
byte for byte, so mock data can't differ. It fails on a box more than 2px
apart (`OLDCHECK_TOLERANCE`), naming the elements where the layouts first
diverge, and writes the current, old and difference images to
`tools/oldcheck/out/`. `OLDCHECK_SIZES` picks the screen sizes;
`OLDCHECK_URL` checks a server you started instead, its pages at their own
sizes. Inline boxes (runs of text) aren't compared: each version rounds glyph
metrics its own way. More old browsers go in `tools/oldcheck/browsers.mjs`.

On every dashboard page it also compares the width of the row of columns
with the width the server reckons for the page's screen and panels
(`site.ColumnsWidth` in `internal/site/layout.go`, which `dlcars check`
uses to warn about columns that wrap). A change to the sidebar's, the
panels' or the content's widths or padding must be made there too, or the
check fails with the page and both widths.

## Conventions

- **Use the spacing tokens, not ad-hoc gaps.** `var(--gap-narrow)` (0.25rem)
  separates the parts of a component (sidebar buttons, bezel pieces, readout
  notches, pill columns); `var(--gap-wide)` (0.5rem) separates rows of buttons
  and pills. Every gap in a new component should be one of the two.
  Between a dashboard's parts (panels, columns across and down, and the
  sections stacked in them) there is one gap, `var(--gap-layout)` (10px),
  which `site.LayoutGap` repeats for the width arithmetic. The content
  starts `var(--inner-curve)` below the lower bar and out from the sidebar,
  where the elbow's inside corner ends; `site.ColumnsWidth` reckons with
  it too.
- **Palette names are fixed; themes remap roles.** The palette names
  (`--gold`, `--mars`, …) are fixed vocabulary: a theme never overwrites them,
  though it may add its own (`--tangerine`). Themes work by re-pointing role
  variables (`--block-7-fill`, `--textbar-fill`, and the component roles
  such as `--active-color`, `--inactive-color` and `--level-low|mid|high`,
  listed in [Themes](../design/themes.md#writing-a-theme)) at palette names.
  In components, use roles for anything with meaning and palette names only
  for deliberate decoration. A role that colors a fill with text on it has a
  text role beside it (`--active-text`), since some themes' fills are dark.
- **Dashboards are laid out for a fixed size.** A page's `screen` is served
  with the stylesheets resolved for it (`internal/render/sized.go`): each
  `@media` width or height query is decided and each `vw`/`vh` becomes px, so
  height queries are as reliable as width ones and `.dash-frame` rules can
  use them. The resolver understands only single `(min|max)-(width|height)`
  conditions in px; its tests fail on anything else. For both at once, nest a
  width block inside a height block: the resolver flattens it, so it never
  reaches a dashboard's browser (use it only in `.dash-frame` and
  `html.sized` rules). Under 1080px tall the frame and the content's text
  shrink in steps, with the elbows' geometry in a table in
  `components.compat.css`; size content in `rem` so it follows the text. Check dashboard changes at 1920×1080 and at
  small sizes such as 1366×768 and 1024×600: the frame must fit, with no
  overflow in `.sidebar`, and the home block must not cover the top
  elbow's curve.
- **The Core's pages fit the window**, phones included: they use the plain
  stylesheets, and the narrow-screen rules in `components.compat.css` apply
  only outside `.dash-frame`.
