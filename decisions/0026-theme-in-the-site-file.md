# 0026 — The site file chooses the theme; THEME is the default

- **Status:** Accepted; how its templates run superseded by
  [0027](0027-templates-are-states.md)
- **Date:** 2026-12-12
- **Builds on:** [0008](0008-site-file.md), [0011](0011-ha-lcars-themes.md),
  [0017](0017-lcards-sliders-in-quickjs.md),
  [0021](0021-follow-lcards-alert-mode.md)

## Context

The theme was a server setting, `THEME` (the app's option), so every site
in a folder shared one, and changing it meant editing the configuration
and restarting. A site for another console that wanted other colors needed
a second server. Home Assistant users also switch themes by time of day or
by mode, and LCARdS's cards take their settings from entities and
templates.

## Decision

- **`theme` in the site file**, at the top for every page and on a page for
  that page alone. `THEME` stays, as the default: the theme of a page whose
  site file chooses none, and of the Core and the pairing page, which belong
  to no site. Nothing breaks for a server that sets only `THEME`.
- **A theme is a name, an entity, or a template.** A name is checked when
  the file loads. `{ entity }` takes a theme's name from the entity's state,
  so an `input_select` of themes lets a control or an automation switch it.
  A `[[[ … ]]]` template is LCARdS's JavaScript, run on the server in a
  small QuickJS engine of its own with `hass` and `states`, as LCARdS runs
  its cards' templates; the entities it reads are those it names as
  `states['…']`. Jinja2 is refused, as in sliders: only Home Assistant runs
  it.
- **A state or result that names no theme changes nothing.** The page keeps
  the theme the setting last named (the default if it hasn't named one
  since the server started), so `unavailable` while Home Assistant
  restarts doesn't reload every console twice. The Core shows the problem
  with the setting's line, and the log says so, once per change, until it
  names a theme again. A template that returns nothing gives the default:
  that's a choice, not a problem. `dlcars check` warns about a select
  whose options aren't themes' names.
- **The theme is worked out for each request**: a page's frame, its alert
  stylesheet (`_/alert?page=`), its charts' and sliders' colors (by their
  page), and the recolored variables of each alert mode, kept per theme.
  Chart drawings are kept per theme; a slider's request already carries its
  colors.
- **A theme change reloads the pages it affects.** A page's stream opens
  with the theme it was drawn with; when an entity the page's theme reads
  changes and the theme comes out another, the stream sends `reload`. A
  page reloads into another theme at most once every 30 seconds, into the
  theme of the moment the 30 seconds end, so a template on a noisy entity
  that flips back and forth doesn't keep reloading old consoles.
- **A template runs once per change of the states it reads.** Its result is
  kept with the states it was run on (each entity's state and last update);
  requests that come while it runs wait for that run. One that runs past
  its 1 second limit is an error, and isn't run again for a minute.

## Consequences

- Sites in one folder can look different, and a page can differ from its
  site (an alert or security page).
- A theme that follows an entity costs a state lookup per request, and a
  template a QuickJS call only when the states it reads change, however
  many requests (a page's charts and sliders) ask at once.
- Switching themes reloads the page rather than swapping its stylesheets
  in place, as an alert does: simpler, and with the 30 seconds between
  reloads, rare.
- Following each Home Assistant user's own theme isn't possible: consoles
  aren't Home Assistant users, and the server's token reads only its own
  user's settings. Following Home Assistant's default theme could be
  another source later.
