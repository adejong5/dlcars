# Architecture

How Duotronic LCARS is built. The reasons behind each choice are in the
[decision records](../../decisions/README.md).

## Packages

| Package | Role |
|---|---|
| `cmd/dlcars` | The commands: `serve` (configuration, the data source, the site folder watcher, the HTTP server) and the site tools `check`, `entities` and `schema`. |
| `internal/config` | Settings from the environment (and `.env`). |
| `internal/ha` | Home Assistant state: the store, the live WebSocket client, the mock source, `Fetch` (a one-off read for the commands), `SelfInfo` (the app's Supervisor info), and files from its web server (`File`: alert sounds, and pictures' images in its `www` folder). |
| `internal/site` | The [site file](../site-file/README.md): its model, the YAML loader and checks, entity checks, built-in presets, pictures' image files (`images.go`), site names and the folder and file watchers (`sites.go`), and the reference (schema and docs tables). |
| `internal/spec` | Duotronic LCARS's side of the [LCARS specification](../design/spec-check.md): the rules index and conformance checklist vendored from a pinned commit (`third_party/lcars-spec/`), the mapping of every rule to how it is met (`conformance.yaml`), and the generated tables and conformance statement ([ADR 0030](../../decisions/0030-lcars-spec-is-the-design-authority.md)). |
| `internal/view` | Pure functions turning raw state strings into display values (formatting, thresholds, gauge geometry). |
| `internal/forecast` | The weather sections' entities' forecasts, which Home Assistant keeps out of their attributes: followed with `weather/subscribe_forecast` and kept as states of their own, `forecast.<object_id>`, among Home Assistant's in the server's source. |
| `internal/clouds` | Follows the whole Earth's clouds for the weather sections' planets: fetches Cloudy Marble's map while a site has a weather section with `clouds: live` (the default), at the width its planets need, and asks every 30 minutes for a new one. |
| `internal/globe` | Draws a weather section's planet: the Earth from orbit over a place, from NASA's Blue Marble and Earth at Night (embedded), lit by the sun at the time, with a cloud map's clouds (darkened and hazed near the place as its weather says), or without one clouds as the weather there says. |
| `internal/chart` | A chart section's spec, and its LCARdS chart card config ([Charts](../site-file/charts.md)). |
| `internal/echarts` | Draws charts: Apache ECharts and LCARdS's chart code (`charts.js`, generated) in a pool of QuickJS engines, returning SVG ([0013](../../decisions/0013-echarts-in-quickjs.md)). |
| `internal/slider` | Draws sliders and works out their service calls: LCARdS's slider card (`slider.js`, generated) in a pool of QuickJS engines ([0017](../../decisions/0017-lcards-sliders-in-quickjs.md)). The same bundle recolors theme variables for an alert mode with LCARdS's transform (`AlertVars`), and picks an alert's sound from LCARdS's sound packs (`AlertSound`, [0021](../../decisions/0021-follow-lcards-alert-mode.md)). |
| `internal/tpl` | The site file's templates (`[[[ … ]]]` and LCARdS's tokens): run on Home Assistant's states, each looking states up from Go as it runs, and run again when what it read changes; each result is a state of its own, `tpl.<hash>`, among Home Assistant's in the server's source (`Resolver.Source`), so the pages follow it as they follow an entity ([0027](../../decisions/0027-templates-are-states.md)). A templated `entity` is a mirror, `tpl.entity_<hash>`: a copy of the entity its template names ([0028](../../decisions/0028-templated-entities-are-mirrors.md)). |
| `internal/jsvm` | The pool of QuickJS engines charts, sliders and templates run in: the first engine compiles its script to bytecode and every engine loads that, each call has a time limit, an engine that fails is replaced, and one left unused for ten minutes is closed. |
| `internal/render` | The embedded templates (frame, component library, pages), static assets, the theme list (one stylesheet per theme; [Themes](../design/themes.md)), and the stylesheets resolved for a page's screen size, served under `/_/static/WxH/` (`sized.go`, [decision 0016](../../decisions/0016-fixed-size-dashboards.md)). Pages link static files under a directory named for the hash of every file and of the stylesheets as resolved for a few screens, `/_/static/v<hash>/`, which browsers keep for a year; each file also has an ETag, and text is served gzipped to browsers that accept it (`assets.go`). |
| `internal/server` | Routes and handlers: the sites and each request's site (`sites.go`, [0020](../../decisions/0020-several-sites-and-console-places.md)), pages, the SSE stream and fallback poll, control actions, `/healthz`, and pairing: the guard on the consoles' port and the Consoles page ([0014](../../decisions/0014-console-pairing-and-https.md)). Pages, fragments, drawings and SVG images of a kilobyte or more are gzipped for browsers that accept it, except on the admin port; the SSE stream is not (`compress.go`). |
| `internal/devices` | The paired consoles: their tokens' hashes, sites and pages in a file, and the codes waiting for approval. |
| `tools/` | `cssgen` (the stylesheet linter), `oldcheck` (layouts in an old Chrome against a current one), `sitedocs` (generates the site file reference and the spec's tables), `lcardscharts` (builds `internal/echarts/charts.js` with Node, from the ECharts and LCARdS releases it pins), `lcardsslider` (builds `internal/slider/slider.js` from the LCARdS release it pins), `halcars` (generates the HA-LCARS themes' color files), `showcase` (builds the README's animated tour, `docs/img/showcase.gif`, from its own site file), `docshots` (takes the documentation's pictures, `docs/img/*.webp`, at twice their size, from its scenes), `specsync` (moves the pin on the LCARS specification and rewrites `third_party/lcars-spec/`). |
| `plugins/dlcars` | The agent skill and Claude Code plugin; `.claude-plugin/marketplace.json` lists it. Its `references/` is generated. |
| `docs/` | This documentation, and its website ([VitePress](releasing.md#the-documentation-website), `docs/.vitepress/`). |
| `addon/`, `Dockerfile`, `compose.yaml` | The Home Assistant app manifest, the image (standalone and app targets), and Compose for the standalone image ([Releasing](releasing.md)). |

## Request flow

1. The browser asks for a page (`/home/ops`: site, then page). With
   pairing on, the consoles' port first checks its device cookie, and shows
   a browser without one a code to approve instead
   (`internal/server/pairing.go`). A paired console opens only its own
   site's pages (`requestSite` in `internal/server/sites.go`), and the
   page it opens is recorded as its place. The server looks the page up in
   that site's index and renders it server-side through `frame.html` and
   `dash.html`, with `<base href="/home/">`, so every relative address
   below is under the site. The browser receives plain HTML.
2. The page opens one Server-Sent Events stream (`_/sse`, so
   `/home/_/sse`). When an entity
   changes, the server renders each element that shows it and sends the
   fragment, rendered once for every stream at those states; htmx swaps it
   in place. Each element also polls
   `_/cells/{id}` every 60 s as a fallback. A chart is an empty box that asks
   `_/cells/{id}` for its drawing, giving its width and height, when the page
   loads and then every 15 s to 5 minutes depending on its span; the
   server draws it at that size. A pie, donut or gauge also asks when one of
   its entities changes: the stream sends an event that only prompts the
   request. A chart or slider whose box changes size asks again.
3. Pressing a control posts to `_/action/{id}`. The server calls the Home
   Assistant service and returns the updated button.
   A slider is drawn like a chart, when it loads and when its entity
   changes, with a transparent control over the drawing: a range input, or
   for an upright slider or a ring a box that reports where it is touched.
   Moving it posts to `_/slider/{id}` (`internal/server/sliders.go`), at
   most five times a second: LCARdS works out the value and the service
   call, the server checks the call is for the slider's own entity, makes
   it and answers with the drawing. While a slider is held, the page drops
   redraws its stream prompts.
4. The Core's tabs (`/`, `/_/pages`) open `/_/sse?watch=site`, which
   carries no entity updates, only a `reload` event whenever a site, its
   problems or its warnings change. Dashboard pages reload only when their
   own site changes, and then only the pages the new build changed
   (`site.ChangedPages`): a stream knows its page. Every page opens its stream with this run of the
   server's boot id (`render.BootID`), and a stream opened with another's,
   from a page drawn before an update or a restart, gets `reload` at once,
   so no console keeps an old page's CSS and scripts. A page on a paired
   console also gets a `goto` event when the admin moves the console, and
   asks `_/goto` where to go. A page of a site that follows LCARdS's alert
   mode gets an `alert` event when `input_select.lcards_alert_mode`
   changes, and asks `_/alert` for its style block of recolored theme
   variables and its alert overlay, which a tap or a timer dismisses with a
   post to `_/alert/dismiss` (`internal/server/alert.go` and `overlay.go`;
   an alert LCARdS aims at a console, which `internal/ha/lcards.go` hears
   as an `lcards_event`, is `targets.go`'s; the answer's `HX-Trigger` may
   name LCARdS's alert sound, which `sound.go` picks and passes on from
   Home Assistant at `_/sound/...`, [ADR
   0021](../../decisions/0021-follow-lcards-alert-mode.md)). The Core
   (`internal/server/core.go`) is the admin's: `/` and `/_/consoles` show
   the site files and the pairing page to the app's sidebar, or standalone,
   on the admin port, to whoever signed in with `ADMIN_KEY` (`AdminHandler`
   in `internal/server/admin.go`, served only over HTTPS by `cmd/dlcars`,
   [ADR 0023](../../decisions/0023-admin-port-always-https.md); everyone on
   the consoles' port, without pairing); a reverse proxy named in
   `TRUSTED_PROXIES` stands for the browser behind it (`proxy.go`); a
   paired console's `/` sends it to its place instead, its status is at
   `/_/status`, and it has no Consoles tab.

Pages are `/<site>/<page>`, and each site's parts are under
`/<site>/_/`. The server's own routes are under `/_/`, which neither a site
nor a page can be named, so they never take a site's or page's name
([ADR 0015](../../decisions/0015-server-routes-under-underscore.md),
[ADR 0020](../../decisions/0020-several-sites-and-console-places.md)).

## Home Assistant data

`ha.Source` is the interface the server depends on: `State(id)`, `All()`,
`CallService(domain, service, data, target)`, and `Subscribe(want)` for change
events: each subscriber, a page's stream, keeps a set of the entities it
wants that changed since it last took them, so a burst (Home Assistant
restarting) is coalesced, never dropped. A page's stream wants the entities
its site shows and the alert helpers. Two implementations:

- **Live:** one WebSocket connection to Home Assistant (or the Supervisor in
  the app), seeded with `get_states` and kept current by `state_changed`
  events. An entity Home Assistant removes (an event with no new state, or
  one missing from the states after a reconnect) goes from the store after
  30 seconds (`ha.RemoveGrace`), and what shows it is drawn again without
  it. Until then it keeps its last state, so an integration reloading
  redraws nothing. After a reconnect, the missing entities wait until
  `get_config` says Home Assistant is `RUNNING` (asked every 5 seconds while
  it starts): one whose integration loads late comes back instead. It
  reconnects with backoff.
- **Mock** (`MOCK=true`, the default outside the app): fabricates any
  entity a page reads, with plausible states per domain, and drifts values.
  Told the range a bar or meter shows (`ha.RangeHinter`), it keeps values in
  that range. All layout work and the tests run offline.

Both also implement `ha.Historian`, which charts read: `History` and
`Statistics` (Home Assistant's `history/history_during_period` and
`recorder/statistics_during_period` over the same WebSocket) and `Location`,
Home Assistant's time zone from `get_config`. The mock's history is a
function of the entity and the time, so a chart drawn again shows the same
past. The server keeps what charts have read (`historyCache`) and asks only
for what changed since, so charts on several consoles share one read.

Numbers arrive as strings; parse them with `view.Num`, which rejects
`unknown`, `unavailable` and non-numeric input. Missing or unavailable values
render as `----` (`view.Placeholder`) followed by the item's unit.

## The site

`site.WatchAll` polls the folder in `SITE` and each site file in it, and
the image files each file's pictures name, which load with it (from the
`images` folder beside it, through an `os.Root`, so nothing outside the
folder is read). It hands each successfully loaded `Site` to
`Server.SetSite` under the file's name, which builds an immutable index
(elements by id and by entity, controls, pages, images) and swaps that
site's in atomically. That site's open pages receive an SSE `reload` event
and refresh. A picture's image is served at `_/image/<hash>.<ext>`, named
for its content, so browsers keep it for a year; one in Home Assistant's
`www` folder (`/local/…`) the server fetches when its site loads and
checks for changes every minute (`internal/server/local.go`, through
`ha.Files`), reloading the pages that show it when it changes; an entity's picture
(`image_entity`) is fetched when a console asks for it, at an address the
stream changes with the entity (`internal/server/entitypic.go`)
([ADR 0025](../../decisions/0025-pictures-from-the-site-folder.md)). A file that fails to load
is reported through `Server.SetSiteError` and that site's previous version
keeps serving; a file removed is `Server.RemoveSite`. Paired consoles'
sites and pages are kept with their pairing in `internal/devices`.

With live data, `site.CheckEntities` compares the site with Home Assistant's
states each time a site loads or the client (re)fills its store, and the
result goes to the log and `Server.SetSiteWarnings`. `dlcars check` runs the
same comparison against a one-off `ha.Fetch`.

### The reference is generated

Each setting is described once, in `internal/site/reference.go`. From those
descriptions and the loader's own rules (`sectionFields`, `itemFields`, the
id patterns, the palette, the built-in presets) come the JSON Schema
(`docs/site-file/site.schema.json`) and the tables between
`<!-- generated: … -->` markers in `docs/site-file/`. After changing a
setting, run:

```sh
go run ./tools/sitedocs
```

The same command copies the user-facing docs into the agent skill's
`plugins/dlcars/skills/dlcars/references/`, re-rooting links (a plugin
installs only its own folder).

`TestReferenceCurrent` and `TestSkillCurrent` fail while the committed files
are stale, and `TestReferenceCoversLoader` fails if a setting the loader
accepts has no description.

## Conventions

- **Element ids are identity.** `{path}-{n}` (and `{path}-casc{n}` for a
  cascade) is the HTML id, the SSE event name, and the poll path. An entity
  can appear on several pages with different presentations because events are
  keyed by element, not entity.
- **SSE fragments are single-line.** `FragmentHTML` flattens whitespace; keep
  fragment templates free of significant whitespace (`<pre>` etc.).
- **Fragments carry their own state.** Live updates replace an element's
  contents, not the element, so anything that changes with state (such as a
  cell's on/off color layer) must be inside the fragment.
- **Scripts are files, never inline.** Every response sends
  `script-src 'self'`, so a `<script>` block, an `on…=` attribute or a
  `javascript:` URL in a template doesn't run; the pages' own script is
  `internal/render/static/page.js`, in plain ES5
  ([ADR 0024](../../decisions/0024-scripts-only-from-files.md)).
- **Never reference `url(#id)` in SVG.** `<base href>` re-roots fragment URLs
  and breaks gradients and filters on every page but the first. Precompute
  solid values server-side instead (see the level meter).
- **The component demo at `/_/components` is the living reference.** When you
  add a component or view spec, add it to the demo too.
- **Keep the pictures current.** After a visible change, rebuild the tour
  (`cd tools/showcase && npm run build`; needs Go, Node and ffmpeg) and
  retake any affected picture in `docs/img/` (`cd tools/docshots && npm run
  shots -- <name>`, its scene in `tools/docshots/scenes.mjs`; needs Go, Node
  and Python 3 with Pillow).
