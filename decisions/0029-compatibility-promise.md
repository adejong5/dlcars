# 0029 — What 1.x keeps working, and how a setting is retired

- **Status:** Accepted
- **Date:** 2026-12-24
- **Builds on:** [0008](0008-site-file.md), [0013](0013-echarts-in-quickjs.md),
  [0014](0014-console-pairing-and-https.md),
  [0015](0015-server-routes-under-underscore.md),
  [0017](0017-lcards-sliders-in-quickjs.md),
  [0019](0019-settings-follow-ha-ha-lcars-and-lcards.md),
  [0020](0020-several-sites-and-console-places.md)

## Context

A version 1.0 tells people that what they build on it will keep working.
What they build is spread over several places: site files, the app's
options, the settings of a server run in a container or from source, the
addresses consoles open (often a kiosk's start page, set once and left),
and consoles paired once on a wall. None of them said what an upgrade
may change.

The site file rejects a setting it doesn't know (`unknown setting`), so a
setting removed in an upgrade stops a working file from loading at all;
there is no quiet failure to rely on. Warnings already exist (a missing
entity, a control on an entity that can't be switched), shown by
`dlcars check` and the Core, and don't stop a site from loading.

Part of a site file isn't ours. A slider's `style` and `text` are
LCARdS's slider card's settings, its presets and components LCARdS's
names (0017); a chart's `style` and sources are LCARdS's chart card's,
drawn with Apache ECharts (0013). Each release bundles one version of
each, built from a pinned commit (`internal/slider/NOTICE.txt`,
`internal/echarts/NOTICE.txt`). When LCARdS renames a key, a newer bundle
reads the old one differently or not at all, whatever we promise.

## Decision

**From 1.0, the version number follows semantic versioning over the
surface below: a patch fixes, a minor release adds, and only a major
release (2.0) removes or changes what the surface says.**

### What is kept

- **The site file:** every setting in `internal/site/reference.go` (and
  so the JSON Schema), its name, its meaning, its values and its default;
  each site a `.yaml` file in the site folder, named after the file; the
  `images` folder beside the site files. A site file that loads without
  errors on 1.x loads on every later 1.x and shows the same thing.
  Warnings may be added: a new warning never stops a site from loading.
- **The app's options:** their names, and the values each takes,
  the theme names included.
- **The server's settings** for a server run in a container or from
  source, as [Settings](../docs/getting-started/settings.md) lists them,
  except those named below: names, values and defaults.
- **The commands** `dlcars`, `dlcars check`, `dlcars entities` and
  `dlcars schema`: their names and flags. Their output may read
  differently; `entities -json` keeps its fields.
- **Page addresses:** `/<site>/` and `/<site>/<page>`, and `/healthz`.
- **Paired consoles:** an upgrade never asks a console to pair again, or
  loses its place. The file they are kept in may change form only if the
  server reads the old form and moves it on.

### What isn't

- **Settings passed to LCARdS:** a slider's `style`, `text`, `preset` and
  `component`, a chart's `style` and its sources' LCARdS settings follow
  the version of LCARdS the release bundles. A release that bundles a
  newer LCARdS says so, with the version, and its notes name any key
  LCARdS changed. The same holds for the LCARdS helpers Home Assistant
  holds (alert mode, 0021) and the HA-LCARS themes' colors (0011).
- **Everything under `/_/`** (0015): the fragments, streams, actions and
  the debug API are the server's own, between it and the pages it serves.
- **How a page looks:** its HTML, class names and drawing may change, so
  long as the site file still means the same thing. A site file has no
  setting for its own CSS, so nothing written depends on the markup.
- **The Core's pages and the log.**
- **Development settings:** `DEV`, `DEBUG_API`, `MOCK`, `MOCK_FROZEN`,
  `MOCK_SOUNDS`, and settings the docs don't list.
- **What a pre-release adds**, until a release ships it.
- **Going back:** a site file using a setting from 1.4 needn't load on
  1.3.

### How a setting is retired

A setting, an option, a value or a theme name is never removed in 1.x. It
is deprecated instead:

1. The old name keeps working, with the meaning it had, until 2.0.
2. `dlcars check` and the Core warn at each use, naming the replacement.
3. The docs keep the old name, in a deprecated note beside the new one.
4. The release's notes list what it deprecated.

2.0 removes what 1.x deprecated, and the notes of the release before it
list everything that will go.

## Consequences

- A renamed setting costs us an alias and a warning for the rest of 1.x,
  so names are reviewed before 1.0 ([0019](0019-settings-follow-ha-ha-lcars-and-lcards.md)
  is the standard they are reviewed against).
- Updating the bundled LCARdS is a change users can feel. Its release
  notes say which version, and read LCARdS's changes for settings site
  files pass through.
- The surface is written down, not checked by a test. A change to
  `reference.go`, the app's options or `config.go` is a change to the
  surface, and is reviewed as one.

## Alternatives considered

- **Promise the settings passed to LCARdS too, translating keys LCARdS
  renames.** One promise over the whole file is simpler to state, but it
  makes every LCARdS rename work of ours, or holds the bundle back until
  2.0, and the translation grows with each one. Users who copy LCARdS
  cards expect LCARdS's current settings, which this keeps.
- **Promise only the app.** Most people run the app, but a container is a
  supported way to run it ([In a container](../docs/getting-started/running.md)),
  and its settings are as much set-and-forget as the app's options.
- **A test that freezes the names.** It would turn a removal into a
  failing build. Deferred: the names are still under review, and the test
  is simple to add once they settle.
