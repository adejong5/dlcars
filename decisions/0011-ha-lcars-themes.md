# 0011 — HA-LCARS themes: generated role colors, one hand-written mapping

- **Status:** Accepted
- **Date:** 2026-12-04
- **Builds on:** [0007](0007-compat-css-is-the-source.md)

## Context

Many people who want LCARS dashboards already run
[HA-LCARS](https://github.com/th3jesta/ha-lcars) on Home Assistant's own
screens, often with [LCARdS](https://github.com/snootched/LCARdS) cards, and
want their wall consoles to match. HA-LCARS ships about twenty themes. Each
assigns the same few **roles** (`--lcars-ui-primary` … `--lcars-ui-quaternary`,
`--lcars-card-top-color` and its siblings, each with a text color) from a
shared palette, and Home Assistant's screens and LCARdS give each role a
fixed job: ui-primary is the frame, ui-tertiary is "on", card-top is the
header elbow over a group of cards.

Duotronic LCARS themes are color overlays over the base's slots (sidebar panels,
header bars, pills, bezels; [0007](0007-compat-css-is-the-source.md)), so the
question is where the translation from HA-LCARS roles to Duotronic LCARS slots
lives.

## Decision

- **One hand-written mapping, `static/ha-lcars.css`**, points each Duotronic LCARS
  slot at the HA-LCARS role that does the same job in Home Assistant and
  LCARdS (the table is in [Themes](../docs/design/themes.md)). It is the only
  place that decides where a role is used.
- **One generated file per theme, `static/theme-<name>.css`**,
  declares that theme's role colors and nothing else. `tools/halcars` writes
  them from HA-LCARS's `themes/lcars.yaml`: it resolves each role through the
  palette in dark mode, writes plain `#rrggbb`, and keeps each role's text
  color where it reaches 4.5:1 contrast, otherwise black or white. The
  output is committed; the tool is rerun when HA-LCARS changes.
- An HA-LCARS theme loads the mapping, then its colors, after the base and
  component sheets. HA-LCARS's themes are named `ha-lcars-<name>`, its
  accent themes for LCARdS `lcards-<name>`: the prefix says where a theme
  comes from, and Duotronic LCARS's own themes have none. The server
  refuses an unknown `THEME` (and the site file an unknown `theme`, [0026](0026-theme-in-the-site-file.md)), and the app's option lists exactly the
  themes there are.
- The components gained **roles** where they had hard-coded or borrowed
  colors (text on lit and dim controls, the current page, the bezel pieces,
  the bar fill), with defaults that keep the built-in themes as they are.
- Level colors, the alert red and colors set in the site file stay the same
  under every theme: they carry meaning, and HA-LCARS's status colors are
  too dark on black to replace them.

## Consequences

- Twenty-one themes cost one mapping sheet; changing where a role appears is
  one edit for all of them.
- Following HA-LCARS is a rerun of the tool. Its colors are data, copied
  under the MIT license, which LICENSE.md reproduces.
- The served theme files are generated, unlike the rest of the CSS
  ([0007](0007-compat-css-is-the-source.md)): they hold only color values, and
  the mapping that gives them meaning is still hand-written.
- HA-LCARS's alert variants and light modes aren't offered.

## Alternatives considered

- **Hand-convert each theme into a template-style overlay.** Twenty-one
  files each deciding the mapping anew, drifting apart, and redone by hand
  when HA-LCARS changes. Rejected.
- **Read the theme at run time from Home Assistant.** The browser on a wall
  console never loads HA-LCARS, and the server would need Home Assistant's
  theme files and a CSS resolver. Rejected: the colors change rarely.
