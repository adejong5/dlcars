---
name: dlcars
description: Design, write, check and fix Duotronic LCARS site files, the YAML that defines server-rendered Star Trek LCARS dashboards for Home Assistant on old hardware (wall tablets, smart displays, Raspberry Pis). Use when the user wants a Duotronic LCARS page or site, wants to plan which pages and sections to show, asks which entities to put where, asks why their site.yaml doesn't load or shows ----, wants a control (button) for a light, switch, lock, fan or climate entity, a slider for a brightness, position, speed, temperature or volume, or a chart of history, or asks what Duotronic LCARS can show.
license: See LICENSE.md in the Duotronic LCARS repository
compatibility: Agent Skills format (agentskills.io). Checking and the entity list need the dlcars command (a clone of the repository with Go, or the dlcars binary on PATH); without it, check settings against references/site-file/site.schema.json yourself.
---

# Duotronic LCARS site files

Duotronic LCARS is a small Go server that renders LCARS dashboards from **one YAML
site file**: pages, the sections on them, the readouts in each section, and
the buttons (controls). There is no code to write and nothing to rebuild:
the server checks the file, reloads it when it changes, and refreshes open
pages. Only the settings in this skill's references exist; anything else is
an error, and there is no templating, scripting or `!include`.

## Where things are

- **The site file:** the path in `SITE` (in `.env` or the environment), by
  default `site/site.yaml` in the repository clone. `site/` is ignored by git.
  The Home Assistant add-on reads `/addon_configs/<repository>_dlcars/site.yaml`
  on the Home Assistant host; with that folder open over the Samba share,
  `SITE` in the clone's `.env` can point at it.
- **The tools:** from the root of a clone, `go run ./cmd/dlcars <command>`;
  or `dlcars <command>` when the binary is on PATH. Both read `.env` from
  the working directory.
  - `check [file]`: problems as `file:line: message` (exit 1), and with Home
    Assistant configured, warnings for entity ids it doesn't have. Exit 0 =
    the file loads.
  - `entities [-json] [-domain d,…] [-area name] [search]`: the user's
    entities with state, name, unit, device class and area.
  - `serve` (the default): the server, on `PORT` (8080).
- **References** (in this skill's folder): `references/site-file/` (the
  format, one page per part, and `site.schema.json`), `references/design/`
  (`dashboards.md`: what goes where; `lcars.md`: the design language;
  `components.md`), `references/examples/site.yaml` (every feature), and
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
   or two plans: the pages (at most 7, each answering one question), and per
   page its columns and sections as a small text sketch, naming each
   section's kind and its entities, plus the page's one or two quick
   controls. Say which you recommend and why.
4. **Write the site file.** Start from the user's file if there is one (keep
   their entities, labels and pages unless asked), otherwise from
   `references/examples/site.yaml` with every example entity replaced. Keep
   the schema line at the top:
   `# yaml-language-server: $schema=../docs/site-file/site.schema.json`
   (the path is relative to the site file; that one suits `site/site.yaml`
   in a clone). Follow the rules below.
5. **Check it:** run `dlcars check` (or `go run ./cmd/dlcars check`) and
   fix every problem. Fix every warning too, or tell the user why one stays:
   a missing entity shows `----` on the console. In Claude Code with the
   Duotronic LCARS plugin, a hook runs the check after each edit and reports back.
6. **Look at it.** If the server isn't running, start it (`go run
   ./cmd/dlcars` from the clone; `MOCK=true` shows fabricated data,
   `MOCK=false` with Home Assistant configured shows real values) and open
   `http://localhost:8080/<slug>`. Pages refresh on each save. With a browser
   tool, take a screenshot of each page at its `screen` size and look for crowding,
   scrolling and `----`. The Core at `/` (in the add-on: Duotronic Core in Home Assistant's sidebar)
   lists the problems and warnings with their lines, and its Pages tab
   (`/_/pages`) the pages' addresses; `/healthz` has them as
   JSON (`site.errors`, `site.warnings`).
7. **Hand it over:** which pages exist and their URLs, any placeholder
   entities to replace, and two or three ideas for later.

## Rules

- **Read-only vs. actionable comes from the domain.** Sensors, binary
  sensors, weather, persons, trackers and updates are items in a section,
  never controls. Controls are for `light`, `switch`, `fan`, `input_boolean`,
  `climate` (on/off) and `lock`. A lock needs `on: unlock`, `off: lock`,
  `inactive_states: [locked]`. A value people set (a light's brightness, a
  cover's or valve's position, a fan's speed, a thermostat's temperature, a
  media player's volume, a humidifier's humidity, an `input_number` or
  `number`) is a `slider` section, not a control. Scripts, scenes and buttons
  have no control type yet: show their state read-only and say so.
- **Pick the section kind from the data** (`references/design/dashboards.md`):
  - `cells` for states and short values, `pill_cols: 1` for long labels.
  - `meters` and `readouts` for one number against a range (`max` required).
  - `bars` for a few values against a maximum.
  - `cascade` for many numbers, in threes per column, without labels.
  - `controls` for a bezel of toggles, with `groups` of control ids.
  - `chart` (`references/site-file/charts.md`) is LCARdS's chart card:
    `chart_type`, `graph_span`, `yaxis`, a `style` block and `sources`
    (`entity`, `name`, `unit`, `float_precision`, ...), in LCARdS's words,
    not `items`/`label`/`decimals`. A `line` or `area` for how a number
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
- **Settings depend on the kind.** `references/site-file/items.md` has the
  table (a chart's sources are in `charts.md`): `segments` only on meters, `color` on bar items, `states`/`alert_*`
  only on cells and cascades. A setting on the wrong kind is an error.
- **Use presets** for repeated settings: the built-ins (`room_temp_f`,
  `room_temp_c`, `percent`, `battery`, `opened`, `motion`, `update`,
  `alert_on`), or the site's own under `presets:`.
- **Numbers on bars, meters, readouts and gauges.** Bind them only to
  entities whose state is a number, and set `min`/`max` to the range the
  value really moves in (room temperatures 50 to 90 °F, not 0 to 120), so
  the fill means something.
- **Colours** are palette names (`references/site-file/colours.md`),
  `var(--name)` or `#hex`. Give each category one colour and keep it across
  pages.
- **Page slugs** are lower-case letters, digits and `-`, and can't be
  `healthz`. Order pages by how often they're used; the first is the home
  screen.
- **Fit the screen.** About 2 to 4 columns per page and no more than a
  dozen readouts in a column at 1920×1080, fewer on a smaller `screen`. If
  it doesn't fit, split the page. Each of the site's `panels` (the Ultra
  layout, `references/site-file/pages.md#panels`) takes a column's width
  from every page.
- **Alerts sparingly.** `alert_states` / `alert_at` / `alert_below` make the
  value blink red; a page that always blinks alerts no one.

## Privacy

The site file and the user's entity ids, names, areas and addresses are
theirs. Keep them in the site file (outside git) and in conversation. Never
put them in the Duotronic LCARS repository's tracked files (examples, docs, tests,
issues) or anywhere public, and never commit `.env` or `site/`.

## Fixing a file the user pastes

Save it to a temporary file, run `check` on it, explain each problem in plain
words at its line, and give the corrected YAML; run `check` again on the fix.
Edit the user's own file only when they ask.
