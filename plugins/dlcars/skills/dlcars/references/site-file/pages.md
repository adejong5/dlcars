<!-- Copied from docs/site-file/pages.md by tools/sitedocs; edit that file, not this one. -->

# Pages

Each page has a block in the frame's sidebar, numbered from 03, and a site
has as many pages as fit there ([How many pages](#how-many-pages)); or the
site file writes the sidebar itself ([The sidebar](#the-sidebar)). The
site block above them, 01 and the site's name, opens the first page:
make it an overview or the site's primary page
([The page frame](../design/dashboards.md#tier-1-the-page-frame)).

```yaml
pages:
  - path: climate            # URL path; lower-case letters, digits, -
    title: Climate           # sidebar block and banner
    banner: Custom Banner    # optional; default "<SITE> • <TITLE>"
    quick_actions: [hvac]         # ctl-nav: this page's quick actions
    columns:                 # a list of columns, each a list of sections
      - - heading: Temperatures
          type: meters
          items: [...]
        - heading: Humidity
          type: bars
          items: [...]
      - - heading: Status
          type: cells
          items: [...]
```

<!-- generated: pages -->
| Setting | Required | Meaning |
|---|---|---|
| `path` | yes | The page's address in its site, as a Home Assistant view's `path` (`/home/climate` in the site `home`). Lower-case letters, digits and `-`; not `healthz`. |
| `title` | yes | Shown on the page's sidebar block and in its banner. A [template](templates.md#page-level-texts) shows its result, live. |
| `banner` |  | The large banner text. Default: the site name and title, drawn in capitals, `EXAMPLE • CLIMATE`. A [template](templates.md#page-level-texts) shows its result, live. |
| `screen` |  | The console size the page is laid out for, in pixels: `1280x800`, from `320x240` to `7680x4320`. In a window of another size the page is scaled to fit. Default: `1920x1080`. A [template](templates.md#layout-settings) reloads the pages it lays out: use one sparingly. |
| `theme` |  | The page's theme, in place of the site's: a theme's name, `{ entity }` or a template ([Themes](pages.md#themes)). |
| `variables` |  | The page's own [variables](pages.md#variables), over its site's of the same names. |
| `quick_actions` |  | Control ids for the quick-action buttons under the banner ([Controls](controls.md)), or `{ control, show_name, show_state, state_content }` ([What a button shows](controls.md#what-a-button-shows)). Keep it to one or two. |
| `columns` | yes | Columns left to right; each is a list of [sections](sections.md) top to bottom, or `{ width, sections }` ([Column widths](pages.md#column-widths)). |
<!-- end generated -->

A page's address is its site's name, then its path: the page `climate` in
`home.yaml` is at `/home/climate`. The name `healthz` is reserved, for sites
and pages alike: the server answers health checks at `/healthz`. Its other
addresses all start with `/_/`, which no site or page can.

## Screen size

Each page is laid out for one console size, its `screen`, and fills it with
no scrolling. Set it to the size of the console that shows the page: the
browser's window size in CSS pixels, which on a tablet is usually its
resolution divided by its pixel ratio (a 1920×1200 tablet with a ratio of 1.5
is `1280x800`). Pages for different consoles can have different sizes.

In a window of another size, the page is drawn at its own size and scaled to
fit, with black bars where the shapes differ. That's how a page shows on a
desktop browser while you build it. When scaling would come within 1% of
drawing the page pixel for pixel, it draws it exactly so, and up to 1% of
the page is cut off at the right and bottom: an Android app's WebView on a
screen of the page's size, such as a kiosk app on a Chromebook, reports a
window a little off the page's shape, and a scale just short of exact
softens every edge and leaves hairlines where shapes meet.

On a smaller screen the frame takes less room, but a page still holds less
than it does at 1920×1080. If a page overflows on its console, it holds too
much: split it.

## Themes

A site's pages take the server's default theme (`THEME`, the app's
**Default theme**), unless the site file chooses one: `theme` at the top for
every page, or on a page for that page alone.

```yaml
title: Demo
theme: nemesis-blue               # every page
pages:
  - path: bridge
    title: Bridge
    theme: ha-lcars-modern        # this page
    columns: [...]
```

A theme is one of three things:

- **A theme's name**, from [Themes](https://lcars.duotronic.dev/design/themes): `classic`,
  `lower-decks`, `nemesis-blue`, `ha-lcars-modern` …
- **An entity whose state is a theme's name:**
  `theme: { entity: input_select.lcars_theme }`. An `input_select` of
  themes' names lets a control, an automation or Home Assistant's own
  screens change the theme.
- **A template that returns one:** LCARdS's JavaScript in `[[[ … ]]]`,
  reading `states['…']`, or text with LCARdS's tokens,
  `{states.domain.object_id.state}` or `….attributes.name}`, both run on
  the server; or Home Assistant's Jinja2, `{{ … }}`, which Home Assistant
  renders:

  ```yaml
  theme: "[[[ return states['sun.sun'].state === 'below_horizon' ? 'nemesis-blue' : 'classic' ]]]"
  theme: "{states.input_select.lcars_theme.state}"
  theme: "{{ 'nemesis-blue' if is_state('sun.sun', 'below_horizon') else 'classic' }}"
  ```

  [Templates](templates.md) says what each kind reads, and when it runs
  again. A Jinja2 template's first result may take up to 5 seconds,
  LCARdS's wait; after that it counts as an error until it comes.

The state or the result is a theme's name in any case. When it names no
theme (`unavailable` while Home Assistant restarts, a typo, a template's
error), the pages keep the theme they have, and the Core shows the problem
with its line until it names one again; a page loaded meanwhile shows the
last theme it named, or the default if it hasn't named one since the
server started. A template that returns nothing (`null`, `''`) gives the
default theme.

When the theme changes, the pages that follow it load again in the new
theme, at most once every 30 seconds: a page whose theme changed again
within them loads in the theme it has when they end. `classic` and a
default of `classic` are the same theme, and don't reload a page. A
template gets 1 second to run; one that takes longer counts as an error,
and isn't run again for a minute, whatever its states do. Without Home
Assistant (in mock mode), only `{{ states('…') }}` is rendered.
`dlcars check` warns about an
`input_select` with options that aren't themes' names.

## Variables

Templates read variables, as LCARdS's cards' templates do: `variables.name`
in JavaScript and Jinja2, `{variables.name}` in a token. They are given at the top
for every page, and on a page for that page, over the site's of the same
names:

```yaml
variables:
  accent: blue                                   # a value
  deck: { name: Bridge, number: 1 }              # any YAML: {variables.deck.name}
  shift: "{states.input_select.shift.state}"     # a template's result
theme: "[[[ return variables.shift === 'night' ? 'nemesis-' + variables.accent : 'classic' ]]]"
pages:
  - path: alert
    title: Alert
    variables:
      accent: red                                # this page's
    theme: "nemesis-{variables.accent}"
    columns: [...]
```

A variable that is a template runs once, however many templates read it,
and they run again when its result changes. A variable's template reads
states, not other variables. A site's `theme` reads the site's variables,
including on a page that has variables of its own; a page's `theme`, the
page's.

## Column widths

Columns sit side by side, each 400px wide unless it says otherwise, and
share any width left over. The page keeps one gap, 10px, between its parts: panels,
columns (across and down) and the sections stacked in them. The content
starts clear of the frame's inside corner, as far below the bar and out
from the sidebar as the corner's curve: 60px on a 1920x1080 screen, 34px
at 1366x768. Columns that don't fit wrap below the others, and as a page
doesn't scroll, a wrapped column may be cut off at the bottom. A column
that needs less, or more, says so with a mapping in place of its list of
sections:

```yaml
    columns:
      - { width: 600, sections: [...] }     # charts
      - { width: 200, sections: [...] }     # sliders, beside them
      - - heading: Status                   # as before: 400px
          type: cells
          items: [...]
```

`width` is a number of pixels, or a length in `px`, `rem`, `em` or `vh`:
the least the column takes on its row before it wraps below the others.
400px suits readouts and pills two across; a column of pills or buttons
one across can be as narrow as 250px, or 150px without a heading, whose
bar needs the room.
Widths that add up to more than the row put the next column on a row of its
own, which can be what you want.

`dlcars check` (and the Core) warns about a page whose columns don't fit
side by side on its `screen`, with the width its panels leave them. Give
its columns widths that fit, or split the page.

## Panels

`panels` (at the top level, beside `pages`) adds columns left of every
page's sidebar, left to right: the extended layout. A panel is one of two
things:

- **A list of [sections](sections.md)**, like a page's column: cells,
  readouts, a controls bezel and so on. Its width depends on the screen:
  350px on a 1920-wide screen, 260px at 1300 wide.
- **A second sidebar**: a mapping with `buttons`, top to bottom, as wide as
  the frame's sidebar. A button presses a control, links to a page (with
  Home Assistant's `tap_action: { action: navigate }`), shows an entity's
  state ([Entity buttons](#entity-buttons)), or only shows its name. Its
  buttons share the panel's height, so they fill it top to
  bottom however many there are, down to 44px each: `dlcars check` warns
  when a panel has more buttons than the shortest page's `screen` holds
  (17 at 768px tall).

```yaml
panels:
  - - heading: Status              # a panel of sections
      type: cells
      columns: 1
      items:
        - { entity: sensor.crew_aboard, name: Aboard }
    - heading: Defense
      type: controls
      groups: [[shields, cloak]]
  - buttons:                       # a second sidebar
      - { name: 11-1524 }
      - { name: JS2B-01, tap_action: { action: navigate, navigation_path: /bridge } }
      - { control: red_alert }
      - { name: 12-0730, color: bluey }

pages:
  - ...
```

<!-- generated: buttons -->
| Setting | Required | Meaning |
|---|---|---|
| `control` |  | A [control](controls.md) id: the button presses it and shows its name, and its state if the control says so. |
| `tap_action` |  | A link to a page, as Home Assistant's and LCARdS's: `{ action: navigate, navigation_path: /climate }`. The button is lit on that page. A `navigation_path` [template](templates.md#layout-settings) swaps the button, live. |
| `entity` |  | An entity whose state the button shows, as a control button shows its own; pressing it does nothing ([Entity buttons](pages.md#entity-buttons)). Or a [template](templates.md#an-entity-written-as-a-template) that names one. |
| `states` |  | An entity button: words for its states, as an item's: `{ on: Motion, off: Clear }`; default the state, its `_` as spaces. |
| `name` |  | The button's text; for a page link, default the page's title, and for an entity button the entity's friendly name. A button with no control, page link or entity shows only its name. A [template](templates.md) shows its result, live. |
| `short_name` |  | A page link's, label's or entity button's short form, shown in place of its name whenever it is set, for a name too long for its place; screen readers still get the name ([Short names](controls.md#short-names)). A control button shows its control's. A [template](templates.md) shows its result, live. |
| `color` |  | A page link or label's [color](colors.md); default the sidebar blocks' colors in turn. A control button: its colors here, as the control's `color`; default the control's. An entity button: its colors, as a control's `color`; off, default the sidebar blocks' colors in turn. |
| `text_color` |  | A page link or label's text [color](colors.md); default the theme's. A control or entity button: its text colors, as a control's `text_color`; default the control's. |
| `show_name` |  | A control or entity button: `false` hides its name here; default the control's ([What a button shows](controls.md#what-a-button-shows)), and an entity button's shown. |
| `show_state` |  | A control or entity button: `true` shows its state here, `false` hides it; default the control's, and an entity button's shown. |
| `state_content` |  | A control or entity button: what its state shows here; default the control's, and an entity button's state. |
<!-- end generated -->

Every page shows the same panels, and they take their width from every
page's content: two panels take about 600px of a 1920-wide screen. Narrow
panels suit one pill across (`columns: 1`) and short names.

## Entity buttons

A button with `entity` shows that entity's state, a sensor's included,
with no control: `NAME · STATE`, as a control button shows its own.
Pressing it does nothing.

```yaml
      - { entity: binary_sensor.deck_motion, name: Deck 2, states: { "on": Motion, "off": Clear } }
```

- Its state shows as its `states` word, or as the state with spaces for
  its underscores: `not_home` reads NOT HOME.
- It's lit, in the theme's on color, while the entity is `on`, and in its
  unavailable colors while it's unavailable, unknown or missing. In any
  other state it's off, in the sidebar blocks' colors in turn.
- It takes a control button's settings: `show_name`, `show_state` and
  `state_content` ([What a button shows](controls.md#what-a-button-shows)),
  and `color` and `text_color` with `active`, `inactive` and `unavailable`
  ([Colors](controls.md#colors)).
- Without `name`, it shows the entity's friendly name.

## The sidebar

`sidebar` (at the top level) lays the frame's sidebar out instead of a
block for each page: buttons, the same as a sidebar panel's, top to
bottom. A one-page site can put the states people glance at most where the
filler was:

```yaml
sidebar:
  - { tap_action: { action: navigate, navigation_path: /main } }   # 03-MAIN, lit on its page
  - { entity: binary_sensor.sickbay_motion, name: Sickbay, states: { "on": Motion, "off": Clear } }
  - { entity: binary_sensor.front_door, name: Door, states: { "on": Open, "off": Closed } }
  - { control: porch }
  - { name: 47-0251 }                                               # fills the rest
```

- Its page links are numbered from 03, as the page blocks are; its other
  buttons aren't.
- Its buttons fill the sidebar as a panel's do, down to 44px each, and
  `dlcars check` refuses more than the shortest page's screen holds (the
  table below).
- A page with no link in the sidebar or a sidebar panel can be reached
  only by its address, and `dlcars check` warns about each. A site that
  writes its sidebar can have more pages than the sidebar holds, linked
  from sidebar panels.

## How many pages

Without `sidebar`, the sidebar has a block for each page, from 03; up to
09, the blocks the pages don't use are filler. The blocks share the
sidebar's height down to 44px each, so a site has as many pages as fit on
its shortest page's [screen](#screen-size), and `dlcars check` refuses
more:

| Screen | Pages |
|---|---|
| 1920x1080 | 13 |
| 1280x800 | 12 |
| 1366x768 | 11 |
| 1024x600 | 9 |
| 800x480 | 6 |

That's with the banner on one line and the quick controls in one row. On a
narrow screen, or with panels taking the width, the quick controls can
wrap onto a second row, and the sidebar is shorter by about a block:
keep the pages, or the sidebar's buttons, one or two under the limit
there.

Past 09, the blocks take 04's to 08's colors in turn, and the closing
block the number after the last.
