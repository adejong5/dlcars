# 0022 — An item's animations are LCARdS's, drawn in CSS

- **Status:** Accepted
- **Date:** 2026-12-10
- **Builds on:** [0001](0001-old-hardware-is-a-primary-constraint.md),
  [0019](0019-settings-follow-ha-ha-lcars-and-lcards.md),
  [0021](0021-follow-lcards-alert-mode.md)

## Context

A cell or cascade value can move to draw the eye: a leak sensor that's on,
a temperature past a limit. The site file named this `alert`, a list of
LCARdS's state keys that turned the value red and blinked it. The same word
names a site's following of LCARdS's alert mode ([0021](0021-follow-lcards-alert-mode.md)),
an unrelated thing, and the red overrode a lit cell's colors.

LCARdS has no setting for a blinking value. It builds one from its card
animations: a `preset` (`blink`, `pulse`, `strobe` …), and with
`trigger: on_entity_change`, a `while` condition it plays as long as it
holds. LCARdS plays them with anime.js in the browser, which old consoles
can't count on ([0001](0001-old-hardware-is-a-primary-constraint.md)).

## Decision

**An item's `animations` take LCARdS's card animation settings, and the
page draws the presets it can as CSS animations.** "Alert" means LCARdS's
alert mode only.

- **Presets:** `blink`, `strobe` and `pulse`, as CSS keyframes with
  LCARdS's default look and timing (opacity, scale and brightness; one way
  per play, back on the next). Others are refused: they play only in
  LCARdS's browser code.
- **Triggers:** `on_load` (always) and `on_entity_change` with `while`,
  LCARdS's conditions (`state`, `not_state`, `above`, `at_least`, `below`,
  `at_most`), on the item's own entity. The server picks the first entry
  whose condition holds each time it draws the value, and gives the value
  that preset's class.
- **What isn't taken, with a reason:** a play on one change (`from_state`,
  `to_state`, a `loop` count, `check_on_load`), since a page redraws a value
  whenever it changes and on a timer, so it would replay; `params`, `ease`,
  `alternate`, `delay`, targets and `map_range`, which the CSS doesn't vary.
  `duration` sets the speed.
- **Colors stay.** An animation moves the value; a lit cell stays lit.
- **Reduced motion:** as in LCARdS, a device set to reduce motion stills
  them, except an entry with `essential_motion: true`.
- **The old names are errors** that give the `animations` to write
  ([0019](0019-settings-follow-ha-ha-lcars-and-lcards.md)): an item's
  `alert`, and the built-in preset `alert_on`, now `blink_on`.

## Consequences

- A card's animations copied from LCARdS mostly carry over, and an agent
  with LCARdS's docs knows the words.
- A blinking value is no longer red, so an animation can't be told from a
  color the theme or alert mode gives.
- More presets need CSS keyframes each; one that needs script (text
  scrambling, SVG drawing) stays out.

## Alternatives considered

- **Keep `alert`, renamed to `blink`.** Our own word for what LCARdS
  already expresses, in a different shape.
- **Play LCARdS's animations with its own code.** Needs anime.js and the
  card code in each console's browser, against [0001](0001-old-hardware-is-a-primary-constraint.md).
