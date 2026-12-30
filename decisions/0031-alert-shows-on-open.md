# 0031 — A page opened during an alert shows it

- **Status:** Accepted
- **Date:** 2026-12-29
- **Builds on:** [0021](0021-follow-lcards-alert-mode.md),
  [0030](0030-lcars-spec-is-the-design-authority.md)

## Context

A site that follows LCARdS's alert mode recolors every open page when the
mode changes. A page opened during an alert followed LCARdS's
`input_boolean.lcards_alert_mode_auto_switch`: with it off, LCARdS's
default, the page kept the theme's colors and showed no alert until the
mode next changed. A console that was off, reloaded by hand, or opened on
a new tablet in the middle of a red alert looked as if nothing were wrong.

The LCARS specification's rule
[A5](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/alerts.md#a5-an-alert-shows-on-every-screen),
a *must*, says an alert shows on every screen.

## Decision

- **A page shows what it would show had it been open all along.** A page
  opened during an alert shows the alert from the start: its colors and,
  unless dismissed, its overlay. LCARdS's auto switch doesn't change this.
- **A dismiss still holds.** An alert dismissed in a browser stays
  dismissed on its pages until the mode changes, as before.
- **No sound on opening.** The alert's sound plays when the mode changes,
  on the pages open then; a page opened later shows the alert silently.

This supersedes [0021](0021-follow-lcards-alert-mode.md)'s "A page opened
during an alert follows LCARdS's auto switch".

## Consequences

- Duotronic LCARS no longer follows LCARdS in this one respect; a
  dashboard in LCARdS beside it can still open in normal colors during an
  alert, with its auto switch off.
- The mapping (`internal/spec/conformance.yaml`) keeps A5 with
  `TestAlertFollow`, which opens a page during an alert with the auto
  switch off and on.
