# 0021 — Sites follow LCARdS's alert mode, recolored by LCARdS's own transform

- **Status:** Accepted; a page opened during an alert following the auto
  switch is superseded by [0031](0031-alert-shows-on-open.md)
- **Date:** 2026-12-09
- **Builds on:** [0011](0011-ha-lcars-themes.md), [0017](0017-lcards-sliders-in-quickjs.md),
  [0019](0019-settings-follow-ha-ha-lcars-and-lcards.md), [0020](0020-several-sites-and-console-places.md)

## Context

LCARdS gives Home Assistant an alert mode: red, yellow, blue, gray and black
alert, and green for normal. One action from an automation, a script or a
dashboard raises it, and every LCARdS dashboard recolors at once. A house
with LCARdS dashboards and Duotronic LCARS consoles wants the consoles to go
to red alert with them.

LCARdS keeps the mode in a Home Assistant helper,
`input_select.lcards_alert_mode`, which its actions set (an action aimed at
some devices fires `lcards_event` instead, and leaves the helper alone). Its
browsers recolor by running each theme color through
`transformColorToAlertMode`: hue pulled toward the alert's, saturation and
lightness scaled, tuned per mode by the Alert Mode Lab's
`input_number.lcards_alert_lab_*` helpers. A page opened during an alert
shows it only if `input_boolean.lcards_alert_mode_auto_switch` is on.
LCARdS's alert overlay card shows its alert symbol over the dashboard, or
in a band across it, until a tap or a timer dismisses it on that screen,
or clears the alert everywhere.

Duotronic LCARS's themes are CSS variables, and its server already receives
every entity change and pushes updates to each page over its stream.

## Decision

- **A site follows the helper, or ignores it.** The site file's `alert`
  is `follow` (the default) or `ignore`. Without the helper, pages keep
  the theme's colors.
- **The colors are LCARdS's.** The server runs LCARdS's own
  `transformColorToAlertMode` and `loadAlertTransformsFromHelpers`, in the
  slider bundle's QuickJS engines
  ([0017](0017-lcards-sliders-in-quickjs.md)), over the theme's variables,
  with the Alert Mode Lab's helpers as Home Assistant has them. The result,
  the variables the mode changes, is cached per mode and Lab settings.
- **A page gets them as one style block.** Each page of a following site
  has `<style id="alert-colors">` after its theme's stylesheets. When the
  helper changes, the page's stream sends an `alert` event; the page asks
  for the new block, swaps it in, and its charts and sliders draw
  themselves again in the new colors. Old browsers handle a swapped style
  element and CSS variables, so nothing else is needed on the console.
- **What a page shows is the browser's, in a session cookie.** A change of
  mode is taken at once. A page opened during an alert follows LCARdS's
  auto switch: with it off, the page keeps the theme's colors until the
  mode next changes. The cookie lets the server tell a page opened afresh
  from its own reloads (after a site file change, or a console moved),
  which keep what the page showed.
- **The overlay is LCARdS's card, drawn by the server.** The site file's
  `alert_overlay` takes the alert overlay card's settings, where the
  consoles can follow them: dismiss modes and timers, `display: band`, the
  symbol's text (and LCARdS's alert message helper), per-condition
  settings. The symbol is LCARdS's SVG in its presets' colors, its bar
  sweep a CSS animation with LCARdS's timing. It comes with the alert's
  style block, as an out-of-band swap; a dismiss is a post, and a timer an
  htmx `load delay`, so the console runs no script of its own. A dismiss
  is kept in a session cookie until the mode changes, so the server's own
  reloads keep it. Settings only a browser running LCARdS can draw
  (screen effects, a card of your own, the symbol's size) are errors that
  say so.
- **Consoles are LCARdS devices.** Each paired console gets an LCARdS
  device id, and the server writes its record in LCARdS's device storage
  (`lcards/storage/device/set`) as a browser running LCARdS does: its name,
  when it was last seen, its browser. It does so when the console is
  approved, when Home Assistant (re)connects, and as the console's pages
  open, at most every ten minutes; unpairing removes the record. A console
  may stand for a Home Assistant user, chosen on the Consoles tab: a label
  only, which actions aimed at the user match.
- **Aimed alerts follow LCARdS's browsers.** The server subscribes to
  `lcards_event`. A `set_alert_mode` event takes, for each console it is
  aimed at (by device id or user id, the integration having resolved
  names), the mode over the helper's current one; the console's pages are
  told over their stream. It holds while the helper keeps the mode it came
  over, and lives in the server's memory, as a browser keeps one until the
  helper changes or the page reloads.
- **The admin can clear one console.** The Consoles tab shows the alert
  each console shows, and its Clear button sets the console's own mode to
  normal, as a `clear_alert` aimed at it would, until the helper next
  changes.
- **Alert sounds are LCARdS's.** When a page takes a new mode, the answer
  that recolors it names the sound to play, which LCARdS's own sound
  packs and resolution order (in the bundle, as the colors are) pick from
  LCARdS's settings: its helpers, and its storage's global, user and device
  scopes, the console standing for both. The server passes the file on
  from Home Assistant, so consoles need not reach it, and a small script
  plays it, guarded for browsers without audio, and reports a blocked or
  failed play for the Consoles tab.
- **Raising alerts stays LCARdS's.** A control can call `lcards.red_alert`
  or `lcards.clear_alert` like any action; mock data sets the helper for
  them as the integration does.

## Consequences

- Consoles recolor with LCARdS's dashboards, in LCARdS's colors, including
  any Alert Mode Lab tuning, and follow a change within a second.
- Updating LCARdS (`tools/lcardsslider`) updates the colors with it.
- Colors the site file writes out as values (hex, CSS colors, HA-LCARS's
  and LCARdS's named colors) don't change; palette names and theme
  variables do.
- LCARdS's screen effects and transitions aren't part of this. Sounds are,
  but a page needs a script to play one, and most browsers play sound only
  after a tap: the Consoles tab says when a console blocked one. Sounds
  from Home Assistant's media library need its signed URLs and stay
  silent.
- Aimed alerts and the user list need an administrator's token: Home
  Assistant passes other events and lists users only to administrators.
  With another token the server logs why, and the consoles follow the
  helper alone.
- An aimed alert is forgotten when the server restarts, where a console's
  colors go back to the helper's.
- The symbol's colors and sweep are copied from LCARdS's alert component
  into the stylesheet, so a change there needs copying by hand.
- Building on the stream exposed a race: a control's answer and the
  stream's update of the same control could both replace its button. Each
  control button now answers into the slot the stream refreshes, and every
  control on an entity keeps up with it, not only the last.

## Alternatives considered

- **Keep aimed alerts until cleared, across restarts.** A console would
  stay in an alert no one remembers raising, unlike LCARdS's browsers.
  Rejected.
- **A user per console that signs in as that user.** Consoles use the
  server's one token; a label is all LCARdS's matching needs.

- **Draw the overlay with LCARdS's card in QuickJS.** It would follow
  LCARdS's settings exactly, but the card animates in the browser with
  scripts old consoles run slowly or not at all, and its screen effects
  are canvas work. Rejected: the symbol is one SVG, and the animation is
  simple CSS.

- **Port the transform to Go.** No engine call, but the colors would drift
  from LCARdS's as it changes, and the Lab's helpers would need porting
  too. Rejected: the bundle already holds LCARdS's code.
- **CSS filters (`hue-rotate`, `grayscale`) on the page.** One line and no
  server work, but the result is not LCARdS's palette, filters on a whole
  page are slow on old hardware, and they recolor photos and charts
  wrongly. Rejected.
- **Alert stylesheets per theme and mode, served as files.** Cacheable, but
  the Lab's tuning would need them rebuilt on every change. Rejected: the
  block is small and computed once per change.
