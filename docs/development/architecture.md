# Architecture

How Duotronic LCARS is built. The reasons behind each choice are in the
[decision records](../../decisions/README.md).

## Packages

| Package | Role |
|---|---|
| `cmd/dlcars` | The commands: `serve` (configuration, the data source, the site file watcher, the HTTP server) and the site tools `check`, `entities` and `schema`. |
| `internal/config` | Settings from the environment (and `.env`). |
| `internal/ha` | Home Assistant state: the store, the live WebSocket client, the mock source, `Fetch` (a one-off read for the commands) and `SelfInfo` (the add-on's Supervisor info). |
| `internal/site` | The [site file](../site-file/README.md): its model, the YAML loader and checks, entity checks, built-in presets, the file watcher, and the reference (schema and docs tables). |
| `internal/view` | Pure functions turning raw state strings into display values (formatting, thresholds, gauge geometry). |
| `internal/chart` | A chart section's spec, and its LCARdS chart card config ([Charts](../site-file/charts.md)). |
| `internal/echarts` | Draws charts: Apache ECharts and LCARdS's chart code (`charts.js`, generated) in a pool of QuickJS engines, returning SVG ([0013](../../decisions/0013-echarts-in-quickjs.md)). |
| `internal/slider` | Draws sliders and works out their service calls: LCARdS's slider card (`slider.js`, generated) in a pool of QuickJS engines ([0017](../../decisions/0017-lcards-sliders-in-quickjs.md)). |
| `internal/jsvm` | The pool of QuickJS engines both run in: each call has a time limit, and an engine that fails is replaced. |
| `internal/render` | The embedded templates (frame, component library, pages), static assets, the theme list (one stylesheet per theme; [Themes](../design/themes.md)), and the stylesheets resolved for a page's screen size, served under `/_/static/WxH/` (`sized.go`, [decision 0016](../../decisions/0016-fixed-size-dashboards.md)). |
| `internal/server` | Routes and handlers: pages, the SSE stream and fallback poll, control actions, `/healthz`, and pairing: the guard on the consoles' port and the Consoles page ([0014](../../decisions/0014-console-pairing-and-https.md)). |
| `internal/devices` | The paired consoles: their tokens' hashes in a file, and the codes waiting for approval. |
| `tools/` | `cssgen` (the stylesheet linter), `oldcheck` (layouts in an old Chrome against a current one), `sitedocs` (generates the site file reference), `lcardscharts` (builds `internal/echarts/charts.js` with Node, from the ECharts and LCARdS releases it pins), `lcardsslider` (builds `internal/slider/slider.js` from the LCARdS release it pins), `halcars` (generates the HA-LCARS themes' colour files), `showcase` (builds the README's animated tour, `docs/img/showcase.gif`, from its own site file). |
| `plugins/dlcars` | The agent skill and Claude Code plugin; `.claude-plugin/marketplace.json` lists it. Its `references/` is generated. |
| `docs/` | This documentation, and its website ([VitePress](releasing.md#the-documentation-website), `docs/.vitepress/`). |
| `addon/`, `Dockerfile`, `compose.yaml` | The Home Assistant add-on manifest, the image (standalone and add-on targets), and Compose for the standalone image ([Releasing](releasing.md)). |

## Request flow

1. The browser asks for a page (`/ops`). With pairing on, the consoles'
   port first checks its device cookie, and shows a browser without one a
   code to approve instead (`internal/server/pairing.go`). The server looks
   the page up in the current site and renders it server-side through
   `frame.html` and `dash.html`. The browser receives plain HTML.
2. The page opens one Server-Sent Events stream (`/_/sse`). When an entity
   changes, the server renders each element that shows it and sends the
   fragment; htmx swaps it in place. Each element also polls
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
   carries no entity updates, only a `reload` event whenever the site, its
   problems or its warnings change. Dashboard pages reload only when the
   site itself changes. The Core (`internal/server/core.go`) is the
   admin's: `/` and `/_/consoles` show the site file and the pairing page to
   the add-on's sidebar, or standalone to whoever signed in with
   `ADMIN_KEY` (`internal/server/admin.go`; everyone, without pairing); a
   console gets its status at `/` instead, and no Consoles tab.

Pages are `/<slug>`. Every other route but `/` and `/healthz` is under
`/_/`, which a slug can't start with, so the server's routes never take a
page's name ([ADR 0015](../../decisions/0015-server-routes-under-underscore.md)).

## Home Assistant data

`ha.Source` is the interface the server depends on: `State(id)`, `All()`,
`CallService(domain, service, data, target)`, and `Subscribe()` for change
events. Two implementations:

- **Live:** one WebSocket connection to Home Assistant (or the Supervisor in
  the add-on), seeded with `get_states` and kept current by `state_changed`
  events. It reconnects with backoff.
- **Mock** (`MOCK=true`, the default outside the add-on): fabricates any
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
render as `----` (`view.Placeholder`).

## The site

`site.Watch` polls the site file and hands each successfully loaded `Site` to
`Server.SetSite`, which builds an immutable index (elements by id and by
entity, controls, pages) and swaps it in atomically. Open pages receive an SSE
`reload` event and refresh. A file that fails to load is reported through
`Server.SetSiteError` and the previous site keeps serving.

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

- **Element ids are identity.** `{slug}-{n}` (and `{slug}-casc{n}` for a
  cascade) is the HTML id, the SSE event name, and the poll path. An entity
  can appear on several pages with different presentations because events are
  keyed by element, not entity.
- **SSE fragments are single-line.** `FragmentHTML` flattens whitespace; keep
  fragment templates free of significant whitespace (`<pre>` etc.).
- **Fragments carry their own state.** Live updates replace an element's
  contents, not the element, so anything that changes with state (such as a
  cell's on/off colour layer) must be inside the fragment.
- **Never reference `url(#id)` in SVG.** `<base href>` re-roots fragment URLs
  and breaks gradients and filters on every page but the first. Precompute
  solid values server-side instead (see the level meter).
- **The component demo at `/_/components` is the living reference.** When you
  add a component or view spec, add it to the demo too.
- **Keep the pictures current.** After a visible change, rebuild the tour
  (`cd tools/showcase && npm run build`; needs Go, Node and ffmpeg) and
  retake any affected picture in `docs/img/`.
