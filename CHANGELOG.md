# Changelog

What changed in each release of Duotronic LCARS, newest first. **Upgrading**
lists what to change before you update; [Upgrades and
compatibility](https://lcars.duotronic.dev/getting-started/compatibility)
says what a release may change.

## Unreleased

### Upgrading
- Site file settings take Home Assistant's names. The old names are refused,
  with the new one in the message:
  - `site` is `title`
  - a page's `slug` is `path`, and its `controls` are `quick_actions`
  - `pill_cols` is `columns`
  - `fit` is `fit_mode`
  - an action's `service` and `service_data` are `perform_action` and
    `data`, and `call-service` is `perform-action`
- Standalone server: `DEVICES` (the paired consoles' file) is `DATA`, the
  folder that file is in. Set `DATA` and remove `DEVICES`.

### What's new
- The LCARS specification followed is its 1 January 2027 state. It allows shading in a picture of a real thing, so the weather's planet is no longer an exception; the only one left is the last fallback font (T2).
- A weather section's `profile` layout takes a `height`: a taller picture
  shows more of the planet below its edge, and its gauges are as tall.
- Controls that are off in a panel's or the sidebar's buttons take a pale
  color of the theme, not the dim gray of controls elsewhere.
- [Upgrades and compatibility](https://lcars.duotronic.dev/getting-started/compatibility):
  what keeps working across 1.x releases.
- A logo, the Daystrom Institute's emblem: the pages' icon in browser tabs and
  the app's icon in Home Assistant.
- [SECURITY.md](https://github.com/adejong5/dlcars/blob/main/SECURITY.md):
  how to report a vulnerability privately.
- The images carry a signed build provenance attestation:
  `gh attestation verify oci://ghcr.io/adejong5/dlcars:X.Y.Z -R adejong5/dlcars`.
- A weather alert's `severity_attribute` and `title_attribute` take a path
  into an attribute, like `Alerts.0.Event`, for integrations that keep their
  alerts in a list.
- A weather section's live clouds keep their own color in a storm: the
  satellites' picture shows it, without darkening.
- The documentation's components page lists its pictures one under another
  on phones and tablets, at a readable size.
- The documentation's pictures are sharp on phones and high-resolution
  screens.
- A control can ask before it acts, with Home Assistant's `confirmation`
  on its `tap_action`: [Asking first](https://lcars.duotronic.dev/site-file/controls#asking-first).
- `short_name` on controls, sidebar and panel buttons and items: the console
  shows it in place of the name, and screen readers still get the
  full name.
- Names are sent in the case they're written and drawn in capitals, so
  screen readers read them as words; a cell's name is now in capitals too.
- The dlcars skill checks the pages it designs against the LCARS
  specification's rules: [Checking against the spec](https://lcars.duotronic.dev/design/spec-check).
- The dlcars skill gives a page's widest column to a chart or a set of
  meters where it can, and keeps readouts and pills in narrow columns.
- State words and alert texts are sent in their own case and drawn in
  capitals, so screen readers read them as words: On, Off, Unavailable, the
  presets' words and the alert symbol's texts; a site file's `states` words
  and alert texts show in capitals whatever their case.
- `dlcars check` and the Core warn about a lock, alarm panel or garage door
  that doesn't ask first, a control's colors under 4.5:1, a name written in
  capitals, a page link beside a control in the sidebar and more than four
  quick actions, each citing the LCARS specification's rule:
  [Design warnings](https://lcars.duotronic.dev/site-file/#design-warnings).
- They also warn about the site's title, a banner or a `states` word written
  in capitals, and `mars`, `red` or a level color on a section, label or page link.
- The documentation states which rules of the LCARS specification Duotronic
  LCARS follows, at a pinned commit, which the server keeps and which a site
  file decides: [Checking against the spec](https://lcars.duotronic.dev/design/spec-check).

### Fixed
- With seven or more pages, the last page block fills the sidebar down to the closing block: no strip of another color touches it.
- Page content starts where the frame's inside curve ends, below the bar and out from the sidebar, so the first section no longer crowds the elbow. Rows of columns are up to 50px narrower: `dlcars check` warns about a page whose columns no longer fit.
- A section heading sits as far from its content as from the section above.
- A page opened during an alert shows it from the start, as a page open all
  along does, whatever LCARdS's auto switch says.
- The site block (01) at the top of the sidebar opens the site's first page.
- Controls that are off read clearly: white text on the default off color, and
  off pills and two-state cells no longer dimmed below a readable contrast.
- During an alert, control text switches between black and white where it
  would no longer read, so it stays readable.
- Sidebar and page-block text is readable in every theme: black or white
  where the theme's own text is too faint on its fill.
- A missing or unavailable value in a cell, bar or meter keeps its unit:
  `---- Mb/s`, as a readout shows it.
- Level colors read from low to high at a glance in every theme: nemesis-blue's
  high is a red (`#cc2233`) apart from its orange medium, and lower-decks-padd's
  medium is gold rather than a second light blue.
- Text stays condensed when the Antonio font can't load, in a narrow face
  of the console's system, and is hidden while Antonio loads rather than
  drawn wide for a moment.
- A weather section's alert shows `----` in the unavailable color while its
  entity is unknown or unavailable, not NO ALERTS.
- A cell or readout whose entity is unavailable or unknown takes the theme's
  unavailable colors, as a control does, not a color that means something
  else.
- Units keep their written case in readouts, gauges and weather pills: `ms`,
  `km/h` and `hPa`, not `MS`, `KM/H` and `HPA`.
- A panel's page links and buttons darken while pressed, as other buttons
  do.
- The ends of bars and of a meter's segments are half circles at every size,
  not rounded corners or stretched ovals.
- Charts' legends and labels show series names in capitals, as the rest of
  the page draws names.

---

Releases up to 0.6.0 are described in their
[release notes](https://github.com/adejong5/dlcars/releases).
