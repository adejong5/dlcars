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

Part of a site file is LCARdS's. Charts and sliders take LCARdS's chart
and slider card settings (0013, 0017), so a card copied from LCARdS works
with its `type` changed (0019). The server reads a chart's settings and
writes them out as LCARdS's chart config (`internal/chart/lcards.go`); a
slider's `style` and `text` go to LCARdS as they are, and its presets and
components are LCARdS's names. Each release bundles one version of
LCARdS, built from a pinned commit (`internal/slider/NOTICE.txt`). When
LCARdS changes a setting, the site file follows it, or a card copied from
LCARdS stops working.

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

- **Settings that are LCARdS's:** a slider's `style`, `text`, `preset`
  and `component`, a chart's `style` and its sources' LCARdS settings
  follow the version of LCARdS the release bundles. When LCARdS changes
  one, the server converts the old form to the new where it can, with a
  deprecation as below; a change it can't convert passes on to site
  files. A release that bundles a newer LCARdS says so, with the version,
  and its notes name each setting LCARdS changed and what to write
  instead. The same holds for the LCARdS helpers Home Assistant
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

From 1.0, a setting, an option, a value or a theme name is not removed
in 1.x. Wherever it can be kept, it is deprecated instead:

1. The old name keeps working, with the meaning it had, until 2.0.
2. `dlcars check` and the Core warn at each use, naming the replacement.
3. The docs keep the old name, in a deprecated note beside the new one.
4. The release's notes list what it deprecated.

2.0 removes what 1.x deprecated, and the notes of the release before it
list everything that will go. Where a name can't be kept (a change in
LCARdS that can't be converted, above), the release's notes say so, and
what to write instead.

Before 1.0, in 0.x releases and their pre-releases, settings change
without a deprecation: the old name is an error that names the new one,
as [0019](0019-settings-follow-ha-ha-lcars-and-lcards.md) says, and the
release's notes list the change. From 1.0 this section replaces 0019's
rule that both names never load.

### Security fixes

A security fix may break any of the above in any release, a patch
included, when keeping it would keep the hole open: make a default
safer, refuse a value or a setting found to be unsafe, drop a behavior,
or ask every console to pair again (a weakness in how pairings are made
or kept). Such a release says so first in its notes, with what to do.
A fix that can keep the old form safely deprecates it instead, as above.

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

- **Promise LCARdS's settings too, keeping our own names where LCARdS
  changes its.** One promise over the whole file is simpler to state, but
  a site file that kept a name LCARdS dropped would no longer take a card
  copied from LCARdS, which is why charts and sliders take its settings
  (0019). The server converts what it can, and says what it can't.
- **Promise only the app.** Most people run the app, but a container is a
  supported way to run it ([In a container](../docs/getting-started/running.md)),
  and its settings are as much set-and-forget as the app's options.
- **A test that freezes the names.** It would turn a removal into a
  failing build. Deferred: the names are still under review, and the test
  is simple to add once they settle.
