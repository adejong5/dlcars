---
name: dlcars
description: Design, write, check and fix Duotronic LCARS site files, the YAML that defines server-rendered Star Trek LCARS dashboards for Home Assistant on old hardware (wall tablets, smart displays, Raspberry Pis). Use when the user wants a Duotronic LCARS page or site, wants to plan which pages and sections to show, asks which entities to put where, asks why their site file doesn't load or shows dashes instead of values, wants a control (button) for a light, switch, lock, fan or climate entity, a slider for a brightness, position, speed, temperature or volume, or a chart of history, or asks what Duotronic LCARS can show.
license: See LICENSE.md in the Duotronic LCARS repository
compatibility: Agent Skills format (agentskills.io). Checking and the entity list need the dlcars command (a clone of the repository with Go, or the dlcars binary on PATH); without it, check settings against references/site-file/site.schema.json yourself.
---

# Duotronic LCARS site files

Duotronic LCARS is a small Go server that renders LCARS dashboards from **YAML
site files**, one per site: its pages, the sections on them, the readouts in
each section, and the buttons (controls). There is no code to write and nothing to rebuild:
the server checks the file, reloads it when it changes, and refreshes open
pages. Only the settings in this skill's references exist; anything else is
an error, and there is no templating, scripting or `!include`.

## Where things are

- **The site files:** `SITE` (in `.env` or the environment) names a folder,
  by default `site/` in the repository clone, ignored by git. Each `.yaml`
  file in it is one site, named after the file (`site/home.yaml` is the
  site `home`; names are lower-case letters, digits and `-`), its pages at
  `/<site>/<page>`. `SITE` may instead name one file, a single site named
  after it. The Home Assistant app reads
  `/addon_configs/<repository>_dlcars/sites/` on the Home Assistant host;
  with that folder open over the Samba share, `SITE` in the clone's `.env`
  can point at it. Each set of consoles that shows its own pages (a bridge
  display, a kitchen tablet) gets its own file; a paired console opens only
  its site's pages.
- **The tools:** from the root of a clone, `go run ./cmd/dlcars <command>`;
  or `dlcars <command>` when the binary is on PATH. Both read `.env` from
  the working directory.
  - `check [file or folder]`: problems as `file:line: message` (exit 1),
    and with Home Assistant configured, warnings for entity ids it doesn't
    have. Exit 0 = every file loads.
  - `entities [-json] [-domain d,…] [-area name] [search]`: the user's
    entities with state, name, unit, device class and area.
  - `serve` (the default): the server, on `PORT` (8080).
  - `schema`: prints the site file's JSON Schema, the same as
    `references/site-file/site.schema.json`.
- **References** (in this skill's folder): `references/site-file/` (the
  format, one page per part, and `site.schema.json`), `references/design/`
  (`dashboards.md`: what goes where; `lcars.md`: Duotronic LCARS's
  layouts, components and layout strategies; `components.md`;
  `spec-check.md`: the LCARS specification's rules a site file decides,
  and those the server keeps), `references/examples/site.yaml` (every feature), and
  `references/getting-started/`.

## Workflow

Skip to step 4 when the user asks for one specific change or already gave
everything needed; then use sensible defaults and say what you chose.

1. **Find out the goal.** Ask a few short questions per turn, skipping
   anything already answered: which consoles (and where they hang), what each
   screen is for, which rooms or systems it covers, and each console's size.
   Every page is laid out for one console size, its `screen` (default
   `1920x1080`), and must not scroll; a smaller screen holds less.
2. **Get the real entities. Never invent entity ids.**
   - Preferred: `dlcars entities -json` (with `-domain` / `-area` / a search
     to narrow it). It needs `HA_HOST` and `HA_TOKEN` in `.env`; if they're
     missing, ask the user to add them (a long-lived access token from their
     Home Assistant profile). Never print, copy or commit the token.
   - Or Home Assistant tools the session has (an HA MCP server): list areas,
     entities and states there.
   - Otherwise ask the user to list them, or write clearly named placeholders
     and list them at the end.
   - Only read from Home Assistant; don't change it unless asked.
3. **Propose a plan.** Read `references/design/dashboards.md` and, for a
   whole site, "Layout strategies" in `references/design/lcars.md`. Offer one
   or two plans: the pages (a few, each answering one question, and no
   more than the sidebar holds on the console's screen: "How many pages" in
   `references/site-file/pages.md`; the first opens from the site block,
   01, set apart from the other page blocks, so make it an overview of the
   site or its primary page), and per page its columns and sections
   as a small text sketch, naming each section's type and its entities,
   plus the page's one or two quick controls. Say which you recommend and why.
4. **Write the site file.** Start from the user's file if there is one (keep
   their entities, names and pages unless asked), otherwise from
   `references/examples/site.yaml` with every example entity replaced. Keep
   the schema line at the top, so editors check the file as it's typed:
   `# yaml-language-server: $schema=<path to site.schema.json>`. The path is
   relative to the site file: `../docs/site-file/site.schema.json` suits
   `site/home.yaml` in a clone. Elsewhere (the app's folder, a folder
   outside the clone), save `dlcars schema` beside the site files and write
   `$schema=site.schema.json`, or give the path to this skill's
   `references/site-file/site.schema.json`. Follow the rules below.
5. **Check it:** run `dlcars check` (or `go run ./cmd/dlcars check`) and
   fix every problem. Fix every warning too, or tell the user why one stays:
   a missing entity shows `----` on the console. In Claude Code with the
   Duotronic LCARS plugin, a hook runs the check after each edit and reports back.
6. **Look at it.** If the server isn't running, start it (`go run
   ./cmd/dlcars` from the clone; `MOCK=true` shows fabricated data,
   `MOCK=false` with Home Assistant configured shows real values) and open
   the page on the admin port, `https://localhost:8443/<site>/<path>`. The
   server pairs consoles, so the admin port is HTTPS with a certificate the
   server made: the browser warns about it once (a browser tool has to be
   told to accept it), then asks for the admin key: `ADMIN_KEY` from
   `.env`, or the key the server made, in `data/admin-key`. Or open
   `http://localhost:8080/<site>/<path>` as a console: it shows a code to
   approve on the admin port's **Consoles** tab. Don't turn pairing off to
   skip either. Pages refresh on each save. With a browser
   tool, take a screenshot of each page at its `screen` size and look for crowding,
   scrolling and `----`. The Core at `/` (in the app: Duotronic Core in Home Assistant's sidebar)
   lists the problems and warnings with their lines, and its Pages tab
   (`/_/pages`) the pages' addresses; `/healthz` has them as
   JSON (each of `sites` with its `errors` and `warnings`).
7. **Check it against the spec.** Go through "What the site file
   decides" in `references/design/spec-check.md` with each page's
   screenshot and the site file: each row links the LCARS specification's
   rule and says what to do in the site file (a dangerous control asks
   first, a control's colors reach 4.5:1, names shortened rather than cut,
   density, one main display …). `dlcars check` warns about a few of them,
   each warning ending with the rule's id (lcars-spec N2). Fix what misses;
   a rule left needs a reason (the user wants it, or the site file can't
   express it).
8. **Hand it over:** which pages exist and their URLs, any placeholder
   entities to replace, each spec rule as met, fixed or left with its
   reason, and two or three ideas for later.

## Rules

- **Read-only vs. actionable comes from the domain.** Sensors, binary
  sensors, weather, persons, trackers and updates are items in a section,
  never controls. Controls are for `light`, `switch`, `fan`, `input_boolean`,
  `climate` (on/off), `lock`, `cover` and `valve`: a press toggles them as
  Home Assistant does (a lock unlocks and locks). A script, scene or button
  is a control with `tap_action: { action: perform-action, perform_action:
  script.turn_on, target: { entity_id: script.x } }`. A control is lit for
  LCARdS's active states (`locked` among them); `state_classification: {
  inactive: [locked], else: active }` lights a lock while it's open. A value
  people set (a light's brightness, a cover's or valve's position, a fan's
  speed, a thermostat's temperature, a media player's volume, a humidifier's
  humidity, an `input_number` or `number`) is a `slider` section, not a
  control.
- **Settings use Home Assistant's, HA-LCARS's and LCARdS's names**
  (`name`, `float_precision`, `tap_action`, `state_classification`,
  `segments`, `var(--lcars-…)`), so a card the user already has mostly
  carries over: `references/site-file/converting.md`. An older name
  (`label`, `decimals`, `kind`, an item's `alert` …) is an error that names the
  current one: rename it.
- **Pick the section type from the data** (`references/design/dashboards.md`):
  - `cells` for states and short values, `columns: 1` for long names.
  - `meters` for one number against a range (`max` required).
  - `readouts` for a labeled value: a number, or any state (`home`, `open`,
    a `states` word such as `Motion`). `max` is optional; on a number it sets
    the colors.
  - `bars` for a few values against a maximum.
  - `cascade` for many numbers, in threes per column, without labels.
  - `controls` for a bezel of toggles, with `groups` of control ids.
  - `chart` (`references/site-file/charts.md`) is LCARdS's chart card:
    `chart_type`, `graph_span`, `yaxis`, a `style` block and `sources`
    (`entity`, `name`, `unit`, `float_precision`, ...), in LCARdS's words,
    not `items`. A `line` or `area` for how a number
    moved, `column` with `statistics` for use per day, `rangeBar` for when
    things were on; `pie` or `donut` for how a total is shared right now
    (several sources), `radialBar` rings or a `gauge` dial for values
    against a range (`style.gauge` `min`/`max`, default 0 to 100, shared by
    every source: a chart per range). One chart per section, two to a
    column at most; it takes more room than a readout.
  - `slider` (`references/site-file/sliders.md`) is LCARdS's slider card,
    for a value people set: one `entity` (a light's brightness, a cover's
    position, a fan's speed, a volume, a temperature, an `input_number`),
    a `preset` (`pills-left-border`, `gauge-basic`, `ring`,
    `picard-gauge-column` ...), and `control`, `style` and `text` in
    LCARdS's words. A sensor's slider only shows. Presets hide the name and
    value: `text: { state: { show: true } }`. No `tap_action` or `rules`.
    Markers, bands and text can show other entities with LCARdS's
    `{states.sensor.demo_mean.state}` tokens, or `states['sensor.demo_mean']`
    in a `[[[ … ]]]` template. Jinja2 (`{{ … }}`) in `style` and `text` is
    rendered by Home Assistant before each drawing, and `control`'s `min`,
    `max`, `step` and `locked` may be templates.
  - `picture` (`references/site-file/pictures.md`) shows an image file
    from the `images` folder beside the site files (`image: deck-plan.svg`)
    or Home Assistant's www folder (`image: /local/deck-plan.svg`; never a
    URL), with `alt_text`, and `frame: bracket` or
    `frame: picture` round it, or none. `height` with `fit_mode` (`contain`,
    `cover`, `fill`) boxes it. Prefer SVG; ask the user for the file.
    `inline: true` draws an SVG from the `images` folder in the page, so
    `currentColor` and `style="fill: var(--orange)"` follow the theme and
    alerts; scripts, links and animations are left out. Instead of
    `image`, `image_entity` shows an `image.`, `camera.` (a still every
    10 seconds) or `person.` entity's picture. `tap_action` is
    `{ action: navigate, navigation_path: /page }` or `none`, nothing else.
  - `weather` (`references/site-file/weather.md`) shows a `weather.`
    entity over a planet, as a sensor scan: the condition on the planet
    and in words, temperature and humidity readouts, today's low and high
    from its forecast, and with `alert: { entity, severity_attribute,
    title_attribute }` an alert beacon by severity. `show` picks the parts
    (`temperature`, `humidity`, `high_low`, `condition`, `alert`);
    `condition` is `icon`, `word` or `both`; `layout` is `scan`,
    `compact`, `profile` or `frame`. The clouds move and storms flash;
    `animate: false` keeps the planet still for the slowest consoles.
- **One main display, the rest narrow.** The largest thing on a page
  should usually be a chart or a set of meters, in the widest column
  (`{ width: 700, sections: [...] }` on a 1920x1080 screen). Readouts and
  pills (cells, controls) stay relatively narrow, in columns around it:
  the default 400px for readouts and pills two across, down to 250px
  for pills or buttons one across. Don't widen them to fill the page.
  A page with no chart or meters still gives one section clearly the
  most room (`references/design/dashboards.md`).
- **Settings depend on the type.** `references/site-file/items.md` has the
  table (a chart's sources are in `charts.md`): `segment_count` only on
  meters, `segments` (colors) on meters and readouts, `color` on bar items,
  `states` only on cells, cascades and readouts, `animations` only on cells
  and cascades. A setting on the wrong type is an error.
- **Templates** (`references/site-file/templates.md`): an item's `name`,
  `unit`, numbers, colors, states' words and animations' `while`, a
  control's `name`, colors and `state_classification: { active }`, and an
  entity button's `name`, words and colors may be `[[[ … ]]]` JavaScript,
  `{states.….state}` tokens or Jinja2, which Home Assistant renders. So
  may the `entity` of an item, a chart source, a control, an entity
  button or a slider (`light.{variables.room}`: it follows the entity the
  template names), a chart source's `name`, `unit` and `color`, a chart's
  thresholds and `yaxis` `min` and `max`, the alert overlay's settings,
  a control's `perform-action` `perform_action`, `data` values and
  `target` ids, worked out at the press
  (`temperature: "{{ state_attr('climate.bridge', 'temperature') | float + 1 }}"`),
  and the site's name, a page's `title` and `banner`, a section's
  `heading` and `color`, a sidebar link's or label's `name`, and a page
  link's or picture's `navigation_path`, which change live without
  reloading the page. Use one only when the value
  must follow something (a `max` at a thermostat's setpoint, a heading
  naming the watched deck). Layout settings (a page's `screen`, a
  column's `width`, a chart's, slider's or picture's size) and `theme`
  take templates too, but each new result
  reloads every console showing the page: avoid them, and never point
  one at a sensor's reading. A template anywhere else (a page's path, a
  section's `type`, a whole `items` list) is structural: the site is
  built from its result and rebuilt, every page reloading, when it
  changes. Use one only when nothing else will do, and build a list
  result only from states the user controls: it is read as part of
  the site file.
- **Use presets** for repeated settings: the built-ins (`room_temp_f`,
  `room_temp_c`, `percent`, `battery`, `opened`, `motion`, `update`,
  `blink_on`), or the site's own under `presets:`.
- **Numbers on bars, meters, readouts and gauges.** Bind them only to
  entities whose state is a number, and set `min`/`max` to the range the
  value really moves in (room temperatures 50 to 90 °F, not 0 to 120), so
  the fill means something.
- **Colors** are palette names (`references/site-file/colors.md`),
  HA-LCARS's `var(--lcars-…)`, LCARdS's `var(--lcards-…)`, a theme's
  `var(--name)`, or CSS colors. Give each category one color and keep it
  across pages.
- **Themes.** `theme` at the top of the file, or on a page, chooses the
  colors: a theme's name (`nemesis-blue`, `ha-lcars-modern`; the list is in
  the schema), `{ entity: input_select.… }` whose state is one, or a
  template that returns one: `[[[ … ]]]` JavaScript reading `states['…']`,
  a `{states.….state}` token, or Jinja2 (`{{ … }}`, which Home Assistant
  renders). Leave it out to take the server's default theme. Ask which
  theme the user wants before choosing one; an HA-LCARS user usually wants
  the `ha-lcars-*` theme they use in Home Assistant
  (`references/site-file/pages.md#themes`).
- **Alerts.** A site follows LCARdS's alert mode (`alert: follow`, the
  default) when Home Assistant has `input_select.lcards_alert_mode`; its
  pages recolor for red, yellow, blue, gray and black alert. Set
  `alert: ignore` for a site that should keep its colors. During an alert
  the pages also show LCARdS's alert symbol until it is dismissed;
  `alert_overlay` takes LCARdS's alert overlay card's settings
  (`dismiss_mode`, `display: band`, `conditions`, …), and `false` turns it
  off. With LCARdS's sounds on, consoles play its alert sounds (LCARdS
  Config decides which; nothing in the site file). A control with `perform_action: lcards.red_alert` or
  `lcards.clear_alert` raises or clears one
  (`references/site-file/alerts.md`).
- **Page paths** are lower-case letters, digits and `-`, and can't be
  `healthz`. Order pages by how often they're used; the first is the home
  screen.
- **Fit the screen.** About 2 to 4 columns per page and no more than a
  dozen readouts in a column at 1920×1080, fewer on a smaller `screen`. If
  it doesn't fit, split the page. Each of the site's `panels` (the extended
  layout, `references/site-file/pages.md#panels`) takes a column's width
  from every page.
- **Animations sparingly.** An item's `animations` are LCARdS's card
  animations, in its words: `preset` (`blink`, `strobe` or `pulse`), and
  `trigger: on_entity_change` with a `while` condition (`state`,
  `not_state`, `above`, `at_least`, `below`, `at_most`), as in `[{ trigger:
  on_entity_change, preset: blink, while: { state: "on" } }]`. They move
  the value and leave its colors alone. "Alert" means LCARdS's alert mode
  only, never a blinking value. A page that always blinks draws no one's
  eye (`references/site-file/items.md#animations`).

## Privacy

The site file and the user's entity ids, names, areas and addresses are
theirs. Keep them in the site file (outside git) and in conversation. Never
put them in the Duotronic LCARS repository's tracked files (examples, docs, tests,
issues) or anywhere public, and never commit `.env` or `site/`.

## Fixing a file the user pastes

Save it to a temporary file, run `check` on it, explain each problem in plain
words at its line, and give the corrected YAML; run `check` again on the fix.
Edit the user's own file only when they ask.
