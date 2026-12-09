# 0019 — Site file settings follow Home Assistant, HA-LCARS and LCARdS

- **Status:** Accepted
- **Date:** 2026-12-09
- **Builds on:** [0008](0008-site-file.md), [0011](0011-ha-lcars-themes.md),
  [0013](0013-echarts-in-quickjs.md), [0017](0017-lcards-sliders-in-quickjs.md)

## Context

Most people who come to Duotronic LCARS already have a dashboard: Home
Assistant's own cards, styled with [HA-LCARS](https://github.com/th3jesta/ha-lcars)
or drawn with [LCARdS](https://github.com/snootched/LCARdS). They want the
same panel on a console that can't run it. Each place a site file names a
thing differently from those (`label` for `name`, `decimals` for
`float_precision`, `on` and `off` for `tap_action`) is a word to look up
and a line to rewrite by hand, or by an agent that has to know both formats.

Charts and sliders already take LCARdS's chart and slider card settings,
because LCARdS's code reads them ([0013](0013-echarts-in-quickjs.md),
[0017](0017-lcards-sliders-in-quickjs.md)). The rest of the site file uses
names of its own, and in places disagrees with itself: a chart source has a
`name` and `float_precision`, while an item in the next section has a
`label` and `decimals`.

## Decision

**Where a site file setting means the same as a setting in Home Assistant's
dashboard YAML, HA-LCARS or LCARdS, it takes that setting's name, shape,
values and default.** A card copied from one of them should need its
`type` changed and its layout keys removed, not its settings translated.

- **Which source wins.** A section that runs LCARdS's code takes that card's
  settings as they are. Otherwise, for anything LCARS-specific (presets
  for a look, state maps, alert colors, color variables), the site file
  follows LCARdS, then HA-LCARS. For general dashboard settings (an
  entity's `name`, `unit`, `min` and `max`, `tap_action`, a view's `path`),
  it follows Home Assistant's own cards. When two sources disagree, it
  follows the one a user converting that kind of section is most likely to
  be copying from, and the docs say which one it follows.
- **Same name, same meaning.** A setting doesn't take a source's name
  unless it also means what the source means. Where Duotronic LCARS can do
  only part of a setting (a `tap_action` with fewer actions), it takes the
  part it can do in the source's shape and refuses the rest with a
  reason, as sliders refuse LCARdS's browser-only keys.
- **Settings with no counterpart keep names of their own** (`screen`,
  `panels`, a cascade), in the same style: lower-case snake_case, and Home
  Assistant's words where it has them.
- **Layout-only keys from Home Assistant** (`grid_options`, `view_layout`,
  `visibility`, `uix`, `card_mod`) aren't errors: `check` warns that it
  ignores them, so a pasted card loads and the warning says what was
  dropped. Every other unknown key stays an error ([0008](0008-site-file.md)).
- **A renamed setting's old name is an error that names the new one**,
  so `check` tells the user exactly what to change. There is no period
  in which both names load: one vocabulary, in the docs and in every
  site file.

## Consequences

- Converting a card is mostly mechanical, and an agent with the LCARdS or
  Home Assistant docs already knows most of the site file's words.
- The site file uses one vocabulary: a source and an item name a value the
  same way.
- Duotronic LCARS follows the naming choices of three other projects,
  including names that wouldn't otherwise be chosen (`float_precision`).
  When one of them renames a setting, the site file gains the new name
  under the same rule.
- Each rename breaks every site file that uses the old name until it is
  edited; the error says what to write instead.
- The settings reference (`internal/site/reference.go`) says which source
  a borrowed setting follows, and [Converting a dashboard](../docs/site-file/converting.md)
  maps the sources' cards and settings to the site file's.

## Alternatives considered

- **Keep our own names and write a converter.** A tool that reads a Home
  Assistant dashboard and writes a site file would work for whole
  dashboards, but not for the card someone copies from a forum post, and
  two vocabularies would stay to be learned. A converter can still come
  later; it is simpler when the names already match.
- **Accept Home Assistant dashboard YAML as it is.** Views, sections and
  cards in Home Assistant's grid don't map to fixed-size LCARS pages
  ([0016](0016-fixed-size-dashboards.md)), and most card types would be
  accepted and then drawn as something else. Rejected: the site file
  describes LCARS pages, and keeps its own structure for them.
- **Match names but not meanings.** Rejected: a setting that looks familiar
  and behaves differently is worse than one with a new name.
