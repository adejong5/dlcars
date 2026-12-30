<!-- Copied from docs/site-file/README.md by tools/sitedocs; edit that file, not this one. -->

# The site file

A site's dashboards are **data, not code**: one YAML file listing its pages,
their sections, the readouts in them, and the controls. Duotronic LCARS reads the
file, checks it, and renders it.

- [Pages](pages.md): paths, titles, banners, columns
- [Sections](sections.md): the section types
- [Items](items.md): the readouts in a section and their settings
- [Charts](charts.md): LCARdS's chart card: history, timelines, pies, gauges, sankeys and more
- [Sliders](sliders.md): LCARdS's slider card: set a brightness, a position, a volume
- [Pictures](pictures.md): an image file, bare or in a frame
- [Weather](weather.md): a weather entity's conditions over a planet
- [Controls](controls.md): buttons bound to entities
- [Presets](presets.md): named bundles of item settings
- [Templates](templates.md): settings whose values come from JavaScript, LCARdS's tokens or Jinja2
- [Colors](colors.md): palette names, HA-LCARS and LCARdS colors, CSS colors
- [Alerts](alerts.md): following LCARdS's red, yellow, blue, gray and black alerts
- [Converting a dashboard](converting.md): from Home Assistant, HA-LCARS and LCARdS

[`examples/site.yaml`](../examples/site.yaml) uses every feature; copy it to
start a site.

## Where it lives

A site file is one site. The server reads every `.yaml` file in the folder
named by `SITE`, each a site named after its file: `home.yaml` is the site
`home`, its pages at `/home/<page>`. Name the files with lower-case letters,
digits and `-`. `SITE` can also name one file, for one site. The file's
name is the site's address; its `site:` setting is the name its pages show.

| Running as | Default |
|---|---|
| `go run` or the container | `site/` under the working directory (ignored by git) |
| Home Assistant app | `/addon_configs/<repository>_dlcars/sites/` on the Home Assistant host: in the app's own folder, not Home Assistant's configuration ([Your sites](https://lcars.duotronic.dev/getting-started/app#3-your-sites)) |

The page at `/`, the Core's **LCARS** tab, shows which files are loaded and
any problems in them; its **Pages** tab has each page's address for
consoles. [More sites](../getting-started/first-site.md#5-add-more-sites)
covers serving several.

## Live reload

The server checks each file every two seconds, and the folder for files
added or removed. **Save a change and every open page it changed
refreshes itself**: all of the site's pages when the change is to what
every page shows (the site's settings, its controls, a page's path or
title), else only those pages. A change with mistakes is rejected: every problem is
listed with its line number in the Core (`/`), in the log and under
its site's `errors` in `/healthz`, and the site's last good version keeps
serving; other sites aren't affected. Fix the file and it loads on the next
check.

## Checking

Problems are reported as `file:line: message`, all at once, with a suggestion
for a misspelled name:

```
home.yaml:14: control "hvc" is not defined under controls (did you mean "hvac"?)
home.yaml:22: unknown preset "openned" (did you mean "opened"?)
home.yaml:31: "segments" does not apply to a bars item (it uses: name, max, unit, float_precision, color)
```

To check a file without the server, run:

```sh
go run ./cmd/dlcars check site/home.yaml    # or site/, every file in it
```

When Home Assistant is configured (`HA_HOST` and `HA_TOKEN`), `check` also
compares the file with Home Assistant's entities and warns about:

- an entity Home Assistant doesn't have, with the closest id;
- a bar, meter or readout on an entity whose state isn't a number;
- a control on an entity that can't be switched, such as a sensor.

```
home.yaml:41: warning: entity sensor.kitchn_temp is not in Home Assistant (did you mean sensor.kitchen_temp?)
```

Warnings don't stop the file loading. The server connected to Home
Assistant checks the same things on every change and lists them under
its site's `warnings` in `/healthz`. `check` exits with status 0 when the file
loads (`-strict` makes warnings count), 1 when it has problems, and 2 when it
can't run; `-offline` skips Home Assistant.

### Design warnings

Loading the file, with or without Home Assistant, also warns about a few
rules of the [LCARS specification](../design/spec-check.md) that a site
file can be seen to miss. Each warning ends with the rule's id, and each
looks only for a clear miss, so a site that follows the rule another way
isn't told it doesn't:

| Warns about | Rule |
|---|---|
| A control that locks or unlocks a lock, arms or disarms an alarm panel (`toggle`, or `lock.unlock`, `lock.open`, `alarm_control_panel.alarm_disarm`), or opens a cover whose id says it is a garage door or a gate (`cover.garage_door`, `cover.front_gate`: `toggle`, `cover.open_cover`, `cover.toggle`), with no `confirmation` | N2 |
| A control whose own `color` and `text_color`, on or off, have a contrast under 4.5:1; only colors the site file fixes (`#hex`, `rgb()`, `black`, `white`, a palette name), not a theme's variable or a color without its text color | C8 |
| A control's, item's, preset's or button's `name`, the site's or a page's `title`, a page's `banner`, or a `states` word (of an item, an entity button or a chart's source) written all in capitals with a word of five letters or more (ALL CLEAR, NOMINAL, not HVAC, OK or NCC-1701); `short_name` is exempt | X5 |
| A section's, label's or page link's `color` that tells a level or an alert: `mars`, `red`, or `var(--level-low)`, `var(--level-mid)` or `var(--level-high)`; not `ice` or `gold`, which are frame colors too, nor the color of a control or an item, which shows its state | P3 |
| A page link and a control side by side in the `sidebar` or a sidebar panel, with no label or entity button between them | Y4 |
| A page with more than four `quick_actions` | I3 |

```
home.yaml:12: warning: control "front_door" locks and unlocks lock.front_door without asking first: add confirmation: true to its tap_action (lcars-spec N2)
```

The file is plain YAML. Home Assistant's `!include` is not supported; keep
the whole site in one file.

## Editor support

[`site.schema.json`](site.schema.json) is a JSON Schema for the site file.
With an editor that understands YAML schemas (VS Code with the Red Hat YAML
extension, or any editor using `yaml-language-server`), put this first line
in your site file for completion, descriptions on hover, and errors as you
type:

```yaml
# yaml-language-server: $schema=../docs/site-file/site.schema.json
```

The path is relative to the site file; the line above suits `site/home.yaml`.
`dlcars schema` prints the same schema. It catches the shape of the file;
`check` catches the rest (control ids that don't exist, missing `max`, and
so on).

## Top level

<!-- generated: top -->
| Setting | Required | Meaning |
|---|---|---|
| `title` |  | The installation's name, as a Home Assistant dashboard's `title`: shown in the frame and in default banners. A [template](templates.md#page-level-texts) shows its result, live. |
| `alert` |  | Whether the pages follow LCARdS's alert mode (`input_select.lcards_alert_mode`): `follow` (the default) recolors them for a red, yellow, blue, gray or black alert; `ignore` keeps the theme's colors ([Alerts](alerts.md)). |
| `alert_overlay` |  | How the pages show an alert, with LCARdS's alert overlay card's settings: the alert symbol over the page, or in a band across it ([The overlay](alerts.md#the-overlay)). `false` turns it off. |
| `theme` |  | The pages' theme ([Themes](pages.md#themes)): a theme's name, `{ entity }` for an entity whose state is one, or a template that returns one: `[[[ … ]]]`, Jinja2 (`{{ … }}`), or text with tokens such as `{states.input_select.lcars_theme.state}`. Default: the server's default theme (`THEME`, the app's **Default theme**). |
| `variables` |  | Values the templates read as `variables.name` (`{variables.name}` in a token): any value, or a template whose result is the value ([Variables](pages.md#variables)). |
| `presets` |  | Your own [presets](presets.md): named sets of item settings. |
| `controls` |  | The [controls](controls.md): buttons, by id, for pages and controls sections to use. |
| `panels` |  | Columns left of every page's sidebar, left to right: each a list of [sections](sections.md), or a second sidebar of `buttons` ([Panels](pages.md#panels)). |
| `sidebar` |  | The frame's sidebar, top to bottom, in place of a block for each page: buttons, as a sidebar panel's ([The sidebar](pages.md#the-sidebar)). |
| `pages` |  | The [pages](pages.md), in nav order. Without `sidebar`, each has a block in the sidebar, and a site has as many as fit ([How many pages](pages.md#how-many-pages)). |
<!-- end generated -->

## A minimal site

```yaml
title: Example

controls:
  hvac: { name: HVAC, entity: climate.house }

pages:
  - path: climate
    title: Climate
    quick_actions: [hvac]                      # ctl-nav: this page's quick action
    columns:
      - - heading: Temperatures
          type: meters
          items:
            - { entity: sensor.living_room_temp, name: Living, preset: room_temp_f }
            - { entity: sensor.kitchen_temp, name: Kitchen, preset: room_temp_f }
      - - heading: Status
          type: cells
          columns: 1
          items:
            - { entity: climate.house, name: HVAC }
            - { entity: binary_sensor.window, name: Window, preset: [opened, blink_on] }
```

For which component suits which entity, see
[Designing dashboards](../design/dashboards.md).
