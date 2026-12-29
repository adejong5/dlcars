# Instructions for AI agents

This repository is Duotronic LCARS: a Go server that renders LCARS dashboards for
Home Assistant from a YAML **site file**. Agents here do one of two jobs; work
out which before you start.

## Building the user's dashboards

If the user wants pages, sections, readouts or buttons on their consoles, you
are writing their site file, not changing the code.

- Read [`plugins/dlcars/skills/dlcars/SKILL.md`](plugins/dlcars/skills/dlcars/SKILL.md)
  and follow it. Its references are in the same folder; the originals are in
  [`docs/`](docs/README.md).
- The site files are in the folder `SITE` names (in `.env`), by default
  `site/`; each `.yaml` file there is a site named after it, its pages at
  `/<site>/<page>`. `SITE` may also name one file. `site/` and `.env` are
  ignored by git: keep it that way.
- Tools, from the repository root: `go run ./cmd/dlcars entities -json`
  lists the user's Home Assistant entities, `go run ./cmd/dlcars check`
  checks the site files, `go run ./cmd/dlcars` serves them on port 8080.
- Don't change the Go code to make a dashboard work. If the site file can't
  express something, say so; that's a feature request.

## Changing Duotronic LCARS itself

- **Start with** [`docs/development/architecture.md`](docs/development/architecture.md)
  (packages, request flow, conventions) and the
  [decision records](decisions/README.md). Old hardware is the driving
  constraint ([ADR 0001](decisions/0001-old-hardware-is-a-primary-constraint.md)).
- **Stylesheets** follow the old-browser rules in
  [`docs/development/css.md`](docs/development/css.md): no `clamp()`,
  `min()`/`max()`, `inset`, flex `gap`, and so on. When you change them,
  run `tools/oldcheck` (see the same page): it compares every page's layout in
  Chrome 103 with a current Chromium.
- **Before you finish**, run:

  ```sh
  gofmt -l .               # must print nothing
  go vet ./...
  go test ./...
  go run ./tools/cssgen    # fails on modern CSS in the stylesheets
  ```

- **Site file settings** are described once, in
  `internal/site/reference.go`. After changing a setting, or a doc the skill
  copies, run `go run ./tools/sitedocs`. It regenerates the JSON Schema, the
  tables between `<!-- generated: … -->` markers, and the skill's
  `references/`. Never edit generated text by hand; the tests fail when it is
  stale.
- **The LCARS specification** is the authority on design
  ([ADR 0030](decisions/0030-lcars-spec-is-the-design-authority.md)).
  When a change affects how one of its rules is met, update
  `internal/spec/conformance.yaml` (never restate a rule) and run
  `go run ./tools/sitedocs`. `go run ./tools/specsync` moves the pin; then
  map each new rule until `go test ./internal/spec` passes.
- **Documentation pages** in `docs/` are also the website (VitePress,
  [Releasing](docs/development/releasing.md#the-documentation-website)):
  give a new page a sidebar entry in `docs/.vitepress/config.mts`, and if
  Node is available, `cd docs && npm ci && npm run build` checks the links.
- **The changelog**: a change users would notice, a small bug fix included,
  adds one brief line under `## Unreleased` in [`CHANGELOG.md`](CHANGELOG.md):
  under **Upgrading** if they must change something before updating,
  otherwise **What's new** or **Fixed**. Then run `go run ./tools/changelog`,
  which writes the apps' copies; the tests fail when they are stale.
- **Docs and comments** describe the code as it is. Don't narrate history
  ("originally", "now", "Phase 2", "revised"); a change's story belongs in
  the commit message.
- **No personal data in tracked files.** Examples, docs and tests use made-up
  entities (`sensor.demo_temperature`, `light.bridge`) and documentation
  addresses (`192.168.1.100`). Never copy a real site file, entity id, area,
  host name, IP address or token into the repository.
