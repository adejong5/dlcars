# Conformance

What a design has to do to say that it follows this specification.

## Two levels

| Level | For | Needs |
|---|---|---|
| **Look** | Anything that shows LCARS: a picture, a poster, a prop, a display nobody touches | Every check under [Look](#look) |
| **Console** | A working screen, with real readings or controls | Every check under [Look](#look) and [Console](#console) |

Only a rule that says *must* is needed for a level. A rule that says *should* may be broken for a
reason, and *may* leaves the choice open. A check that starts with a condition counts only where the
condition is true.

The levels are about this specification only. They do not say that a design is safe, or that it
meets the law on accessibility.

## Saying so

A design that passes may say so, with four things:

1. The level.
2. The date or commit of the specification that it was checked against.
3. The look and the theme.
4. Any *must* that it breaks, by its id. A design that lists one follows the specification *except*
   for that rule.

For example: *Follows lcars-spec, Console level, as of 1 January 2027. Classic look, TNG 2369.
Except U5: its slider clicks at each step.*

This is a statement by the maker. Nobody checks it or approves it.

## Match percentage

A design may also say how much of its level it meets, as a percentage:

> checks passed ÷ checks that apply × 100, rounded down

- **All the checks of the level count,** and each counts the same. For Console, that is the checks under
  Look and Console together.
- **Contrast and motion count once for each alert.** See [Alerts in the count](#alerts-in-the-count).
- **A check that does not apply is left out.** Only a check whose condition is not true, such as those
  on sound in a silent design, does not apply.
- **A check that nobody looked at, or that could not be judged, has not passed.** The statement names it.
- **A check passes for several screens** only if every one of them passes it.
- **A project with several looks, themes or examples** may test each one on its own. Each result keeps its
  own statement. The results are given together as a list or a range, such as 81 to 97%, and not as an
  average, which would hide a low one.
- **Only a design that passes every check is at 100%.** At less than that, the statement still names each
  *must* that is broken. The percentage does not say how much a failed check matters.

For example, a silent console whose motion is the same in every alert has 49 checks: the 48 rows
below, with the row on contrast in an alert counted five times, less the three on sound. If two fail, it
passes 47 of 49, a 95% match. A project can show its percentage with a [badge](../badge/README.md).

### Alerts in the count

A failure in one alert does not fail the whole rule. For each theme tested, these checks have a result for
each mode, and each result counts as one check:

| Check | Counts for |
|---|---|
| Contrast of usable controls ([C8](color.md#c8-usable-controls-have-a-contrast-of-at-least-45-to-1), [C9](color.md#c9-an-alert-recolors-the-whole-theme)) | The normal state, and each of the five alerts: six results |
| A check under [Motion](#motion-if-anything-moves), if the motion it covers changes in any alert | The normal state, and each of the five alerts: six results |
| A check under Motion, if that motion is the same in every alert | One result |
| Any other check | One result, for the normal state and the alerts together |

- **Motion changes in an alert** if something starts, stops, or moves in another way, such as an alert
  symbol with a sweep of light. A new color alone is not a change of motion.
- **An alert that the design does not have** fails C10, and its other results are left out.
- **The statement names the alerts that fail,** such as *Except C9 (black)*. A rule is met in full, and
  the level with it, only when it passes in every mode.

## Look

### Shape

| | Check | Rule |
|---|---|---|
| ☐ | The background is pure black, and content sits on black | [L1](principles.md#l1-the-background-is-black) |
| ☐ | The frame has at least one elbow, with a curved outer and inner corner | [L2](principles.md#l2-elbows-make-the-frame) |
| ☐ | A black gap parts every block, segment and bar | [L3](principles.md#l3-black-gaps-part-the-pieces) |
| ☐ | Every part is filled with flat color: no gradient, shadow, bevel or glow, except in a picture of a real thing or an animation that shows information | [L4](principles.md#l4-color-is-flat) |
| ☐ | The curves are circular, and every cap is a half circle | [G2](geometry.md#g2-the-outer-curve-is-a-third-to-two-thirds-of-the-bar-width), [G6](geometry.md#g6-a-cap-is-half-a-circle) |
| ☐ | Nothing touches an elbow's inner curve | [S2](spacing.md#s2-content-clears-the-inner-curve) |
| ☐ | There is a banner, and one part is clearly the largest, unless the screen is a tile wall. An even group of sliders, charts or pictures counts as one part | [Y1](layouts/README.md#regions) |

### Text

| | Check | Rule |
|---|---|---|
| ☐ | Names, labels and titles are in capitals, in a condensed sans serif, and so is any fallback typeface | [L6](principles.md#l6-text-is-condensed-capitals), [T2](typography.md#t2-the-typeface-is-a-condensed-sans) |
| ☐ | Numbers in a column line up on the right, with the same number of decimal places | [T6](typography.md#t6-numbers-line-up-on-the-right) |
| ☐ | A name that does not fit is shortened, not shrunk | [T8](typography.md#t8-long-labels-are-shortened-never-shrunk) |
| ☐ | Units keep their usual case | [T9](typography.md#t9-units-keep-their-written-case) |
| ☐ | The smallest text that carries information can be read from where the screen is used | [P2](principles.md#p2-a-screen-can-be-read-from-where-it-is-used) |

### Color

| | Check | Rule |
|---|---|---|
| ☐ | The theme has a color for every role | [C1](color.md#c1-a-theme-fills-these-roles) |
| ☐ | Alert and level colors are not used as decoration, and alert colors mean the same everywhere | [P3](principles.md#p3-color-is-assigned-by-role) |
| ☐ | Levels can be told apart at a glance as low, medium and high, and change in flat steps. A slider or gauge may run through a range of colors, from the theme or not | [C6](color.md#c6-levels-read-as-low-medium-and-high-at-a-glance) |
| ☐ | Every state and level on a readout is also shown by a word, a number, a shape or a place | [X7](accessibility.md#x7-on-a-readout-color-is-never-the-only-sign) |

### Motion, if anything moves

| | Check | Rule |
|---|---|---|
| ☐ | Nothing flashes more than three times a second, except small parts within the size limit, and never a large red area | [M5](motion.md#m5-fast-flashing-has-a-size-limit) |
| ☐ | A strobe is on small parts only, and is no faster than 10 Hz | [M3](motion.md#m3-a-strobe-is-fast-and-small) |
| ☐ | Blinks all fade, or all switch hard | [M2](motion.md#m2-a-blink-stays-readable-while-dim) |
| ☐ | Numbers change in one step | [M6](motion.md#m6-numbers-change-at-once) |
| ☐ | The opening of a screen plays once | [M8](motion.md#m8-a-screen-builds-outward-from-its-elbows-once) |
| ☐ | No reading is shown by motion alone | [M11](motion.md#m11-a-calmer-screen-keeps-every-reading) |

## Console

### Readings and controls

| | Check | Rule |
|---|---|---|
| ☐ | Everything that acts is drawn as a control, and nothing else is | [P1](principles.md#p1-a-control-never-looks-like-a-readout), [I5](information.md#i5-what-can-be-changed-is-a-control-and-what-cannot-is-a-readout) |
| ☐ | Controls sit in a framed group of their own or in the sidebar, and each has a name | [B4](components/README.md#control-or-readout) |
| ☐ | Readings and controls of one system are in separate groups | [I2](information.md#i2-readings-and-controls-of-one-system-share-a-screen) |
| ☐ | In the sidebar, blocks that open screens and blocks that switch things are in separate groups | [Y4](layouts/README.md#the-sidebar) |
| ☐ | Every control shows each state it can have | [B1](components/README.md#states) |
| ☐ | A part tied to a real state takes that state's color, by the same rule on every screen | [C5](color.md#c5-parts-that-show-a-state-take-its-color) |
| ☐ | Unavailable looks different from off | [C4](color.md#c4-on-off-and-unavailable-look-different) |
| ☐ | If a color marks a system, it is not the only sign of it | [I4](information.md#i4-a-color-keeps-its-meaning-across-screens) |

### Pressing

| | Check | Rule |
|---|---|---|
| ☐ | Everything that is pressed by finger has a touch area of at least 8 mm each way | [B5](components/README.md#size-to-press) |
| ☐ | A press shows at once | [M9](motion.md#m9-a-press-shows-at-once) |
| ☐ | A pill or button shows its current state with color, visibility or animation, and not with text | [B2](components/README.md#showing-the-state), [N1](interaction.md#n1-a-press-is-answered-at-once) |
| ☐ | An action that is dangerous or hard to undo asks first | [N2](interaction.md#n2-a-dangerous-action-asks-first) |
| ☐ | The main action of a control is a single press | [N6](interaction.md#n6-the-main-action-is-a-single-press) |

### Alerts and missing values

| | Check | Rule |
|---|---|---|
| ☐ | All five alerts and a normal state exist | [C10](color.md#c10-there-are-five-alerts) |
| ☐ | Controls that can be used keep their contrast in the alert. This check counts once for each of the five alerts | [C9](color.md#c9-an-alert-recolors-the-whole-theme) |
| ☐ | The whole screen goes to an alert only for something that concerns everyone | [A1](alerts.md#a1-the-size-of-the-sign-matches-the-size-of-the-trouble) |
| ☐ | An alert shows its name in words | [A3](alerts.md#a3-an-alert-says-what-it-is-in-words) |
| ☐ | The alert's symbol is easy to put away, and does not stay over the controls | [A4](alerts.md#a4-an-alert-does-not-hide-the-way-to-act-on-it) |
| ☐ | A screen opened during an alert shows it | [A5](alerts.md#a5-an-alert-shows-on-every-screen) |
| ☐ | A missing value shows dashes, never zero or an unmarked old value | [A6](alerts.md#a6-a-missing-value-shows-dashes) |

### Sound, if there is any

| | Check | Rule |
|---|---|---|
| ☐ | Each sound has one meaning, and is also shown on the screen | [U1](sound.md#u1-sounds-are-short-clean-and-few), [U2](sound.md#u2-a-sound-is-never-the-only-sign) |
| ☐ | Changing values and the steps of a slider are silent | [U5](sound.md#u5-dragging-hovering-and-changing-values-are-silent) |
| ☐ | Nobody is meant to rely on the screen as a smoke alarm | [U6](sound.md#u6-an-alert-sounds-when-it-starts-and-then-lets-people-think) |

### Accessibility

| | Check | Rule |
|---|---|---|
| ☐ | In the normal state, the text of every control that is active and can be used has a contrast of at least 4.5:1 | [C8](color.md#c8-usable-controls-have-a-contrast-of-at-least-45-to-1) |
| ☐ | Text shown in capitals is stored in its normal case | [X5](accessibility.md#x5-text-is-stored-in-normal-case-and-drawn-in-capitals) |
| ☐ | The current control and the current page look different from the others | [X6](accessibility.md#x6-the-current-control-and-page-stand-out) |

## After the checks

A screen can pass every check and still look like an imitation. These *should* rules most often make
the difference:

- Many small parts around one large one ([L8](principles.md#l8-many-small-parts-surround-one-large-one)).
- Two gap sizes, one narrow and one wide ([S1](spacing.md#s1-two-gap-sizes-narrow-and-wide)).
- Bars and sidebars split into pieces of different lengths ([L3](principles.md#l3-black-gaps-part-the-pieces)).
- Few places with the accent ([C2](color.md#c2-the-accent-is-rare)).
- Four text sizes at most, with nothing between large and small ([T11](typography.md#t11-a-screen-uses-four-text-sizes-at-most)).
- No large empty area ([K3](looks.md#k3-a-screen-is-dense-in-either-look)).
- Little motion ([M1](motion.md#m1-at-rest-only-small-parts-move)).

## Standing

The levels, the match percentage and the way to state them are this specification's own. They are **adopted**.
