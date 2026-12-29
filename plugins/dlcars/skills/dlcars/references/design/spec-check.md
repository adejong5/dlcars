<!-- Copied from docs/design/spec-check.md by tools/sitedocs; edit that file, not this one. -->

# Checking a design against the spec

The [LCARS specification](https://github.com/adejong5/lcars-spec) writes
down how an LCARS screen is built, as numbered rules that say *must*,
*should* or *may*. Duotronic LCARS keeps most of them itself: the frame,
the shapes, the type, the motion, and the question a control asks before
it acts. The rules on this page are the ones a site file decides. Go
through them with a page's screenshot at its `screen` size, and its site
file, before calling the page done.

For each rule, a page either meets it, is fixed to meet it, or leaves it
for a reason worth writing down (the user wants it that way, or the site
file can't express it).

## Must

These are the spec's *musts*: a page that misses one doesn't follow it.

| Rule | Check | In the site file |
|---|---|---|
| **N2** A dangerous action asks first ([interaction](https://github.com/adejong5/lcars-spec/blob/main/spec/interaction.md)) | Every control that is hard to undo or affects safety asks first: a lock, a garage door or gate, an alarm panel, a valve, a script that can't be taken back, a control that raises an alert. | `tap_action: { …, confirmation: true }` ([Asking first](../site-file/controls.md#asking-first)). The answer button names the call by itself (UNLOCK FRONT DOOR). |
| **C8** Usable controls have a contrast of at least 4.5 to 1 ([color](https://github.com/adejong5/lcars-spec/blob/main/spec/color.md)) | A control's text reaches 4.5:1 on its color, in each state it can be pressed in. The theme's own colors do. | A control's `color` and `text_color`, each state's: on a color, black or white text, whichever contrasts more; one of them always passes. [Contrast](#contrast) shows how to work it out. |
| **C5** Parts that show a state take its color ([color](https://github.com/adejong5/lcars-spec/blob/main/spec/color.md)) | Two controls in the same state have the same color, on every page: one light isn't gold when on and another blue. | Leave `color` to the theme, or give every control of a kind the same `color`; a preset sets it once. |
| **C7** On a readout, color is never the only sign ([color](https://github.com/adejong5/lcars-spec/blob/main/spec/color.md)) | A readout that shows a state or a level by color also shows it by a word, a number or a place. | `states` words on a readout or cell (`{ "on": Motion, "off": Clear }`), rather than a color alone. |
| **P3** Color is assigned by role ([principles](https://github.com/adejong5/lcars-spec/blob/main/spec/principles.md)) | Red, the alert colors and the level colors mean something wherever they appear, and nothing else is drawn in them. | No `red`, `mars` or alert color as a section's, button's or label's color for looks. |
| **A1** The size of the sign matches the size of the trouble ([alerts](https://github.com/adejong5/lcars-spec/blob/main/spec/alerts.md)) | A value past its limit takes the alert color where it stands; a part that needs a person lights its own cell or tile; a whole-screen alert is only for what everyone must act on or know. | An item's `max` or `segments`, or `animations` with `while`, for one part; [an alert](../site-file/alerts.md) only from automations for the house as a whole, never for a low battery. |
| **T8** Long labels are shortened, never shrunk ([typography](https://github.com/adejong5/lcars-spec/blob/main/spec/typography.md)) | No name is cut off or wraps on the screenshot. | Shorten in this order: drop the word that says what kind of thing it is (Galley Light → Galley), then abbreviate the rest (GLY) with [`short_name`](../site-file/controls.md#short-names). A short form the designer picks comes first. |
| **X5** Text is stored in normal case and drawn in capitals ([accessibility](https://github.com/adejong5/lcars-spec/blob/main/spec/accessibility.md)) | Names, `states` words, titles and alert texts are written the way they're said; the screen draws them in capitals. | `name: Front Door`, `states: { "on": Open }`. Acronyms and codes keep their capitals (HVAC, 47-0251). |
| **B4** Controls sit in a framed group of their own ([components](https://github.com/adejong5/lcars-spec/blob/main/spec/components/README.md)) | What can be pressed is in a `controls` section, the quick controls or the sidebar, and every control carries a name. Readouts are elsewhere. | A `controls` section holds controls only; in a sidebar, keep the [entity buttons](../site-file/pages.md#entity-buttons) that only show a state away from the controls. |
| **Y4** Sidebar blocks that open pages and those that switch things are kept apart ([layouts](https://github.com/adejong5/lcars-spec/blob/main/spec/layouts/README.md)) | In a [sidebar](../site-file/pages.md#the-sidebar) or sidebar panel, page links and controls are two groups with a filler block between. | Order the `sidebar` buttons links first, then `{ name: 47-0251 }` as a filler, then controls. |
| **B5** Anything pressed by finger has a touch area of at least 8 mm ([components](https://github.com/adejong5/lcars-spec/blob/main/spec/components/README.md)) | Each control is at least 8 mm wide and tall on the real screen. | Work out the console's pixels per millimeter ([Touch size](#touch-size)); fewer controls in a row, fewer pages in the sidebar, or a smaller `screen` makes each one larger. |
| **Y1** One part is clearly the largest ([layouts](https://github.com/adejong5/lcars-spec/blob/main/spec/layouts/README.md)) | The page has one section clearly larger than the rest, its main display. A tile wall, a page of equal tiles, is the exception. | [Column widths](../site-file/pages.md#column-widths): a wide column for the main section and narrow ones around it. |

## Should

The spec's *shoulds*: miss one only for a reason.

| Rule | Check | In the site file |
|---|---|---|
| **P5** One screen does one job | The page answers one question or runs one system, and fits its console without scrolling. | Split a page that does two jobs; [How many pages](../site-file/pages.md#how-many-pages). |
| **I1** A set of screens is sorted by place or by system | The pages follow one order, rooms or systems, and the other sorts the sections inside a page. | Page `title`s that read as one list: Bridge, Galley, Quarters; or Lights, Climate, Security. |
| **I2** Readings and controls of one system share a screen | A system's readings and the controls that change them are on the same page, side by side, in separate sections. | A `readouts` section beside the `controls` section of the same system. |
| **I3** The most used comes first | The one to four controls used most are the page's quick controls; the most important reading is the main display or beside the title. | `quick_actions`: one or two, never more than four; the main section in the widest column. |
| **L8** Many small parts surround one large one | Around the main display, the page is built from many small parts of a fixed size. | Cells, meters and readouts in the narrow columns, rather than a few large sections. |
| **I6**, **K3** A screen is dense | A full screen holds about 50 to 90 small blocks, pills and bars (a tall handheld about 25 to 45), plain black covers about a sixth of it as gaps, and no empty area is larger than about a tenth of the screen. | Count them on the screenshot. Fill a large gap with a section; trim a page past 90. |
| **C2** The accent is rare | The accent marks only what is on, selected or needs attention: about a tenth of a *Picard* screen, more on a classic one. | The accent color isn't a section's or button's color for looks. |
| **C6** Levels read as low, medium and high at a glance | A graded value has three colors in an order a reader sees without a key: cool to hot, or dark to light, in separate steps. | A meter's or bar's `segments`: three, such as `ice`, `gold` and `mars`, or three shades of one color; the theme's level colors by default. |
| **M1** At rest, only small parts move | With no alert, about a twentieth of the screen moves: changing numbers, a cascade, a scanning line. | `animations` play only `while` something needs a look; at most one cascade on a page. |
| **A2** Red means act now, and yellow means be ready | A red alert is for smoke, a break-in or a leak; yellow for a storm warning or a door left open at night. Blue, gray and black mean what the designer writes down. | The automations that raise alerts; a comment in the site file for what each other color means. |

## Contrast

The contrast of two colors is (L1 + 0.05) / (L2 + 0.05), L1 the lighter
one's relative luminance. A color's relative luminance, from its red, green
and blue as 0 to 1:

1. Each channel c becomes c / 12.92 if c ≤ 0.04045, otherwise
   ((c + 0.055) / 1.055)^2.4.
2. L = 0.2126 R + 0.7152 G + 0.0722 B.

White is 1 and black 0. Black text on `#FF9966` is 10:1; white on it is
2.1:1. When neither black nor white reaches 4.5:1 on a color, the color is
too close to middle gray for text: pick a lighter or darker one.

## Touch size

A console's pixels per millimeter are its diagonal in pixels divided by
its diagonal in millimeters (inches × 25.4). A control needs 8 mm × that,
in pixels, each way.

| Console | Pixels per mm | 8 mm |
|---|---|---|
| 10.1" 1280x800 tablet | 5.9 | 48 px |
| 7" 1024x600 display | 6.7 | 54 px |
| 15.6" 1920x1080 screen | 5.6 | 45 px |

Measure each control on the screenshot at the page's `screen` size. The
sidebar's blocks share its height down to 44 px each; on a small, sharp
screen, fewer pages give each block more.

## Reporting

Give the user each rule as met, fixed, or left with its reason. A rule
left because the site file can't express it is a feature request for
Duotronic LCARS.
